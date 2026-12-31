package indexprep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

const (
	WorkerModeArgument                 = "--codeindex-index-worker"
	WorkerProcessEnvironment           = "CODEINDEX_INDEX_WORKER_PROCESS"
	WorkerCPUPercentEnvironment        = "CODEINDEX_INDEX_HARD_CPU_PERCENT"
	WorkerCommitBytesEnvironment       = "CODEINDEX_INDEX_HARD_MEMORY_COMMIT_BYTES"
	WorkerGoMemorySoftBytesEnvironment = "CODEINDEX_INDEX_GO_MEMORY_SOFT_BYTES"
	workerGenerate                     = "generate"
	workerUpdate                       = "update"
	workerProgress                     = "progress"
	workerResult                       = "result"
	workerError                        = "error"
	workerUnexpectedExit               = "indexprep: isolated index worker exited without a result"
	workerInvalidFrame                 = "indexprep: isolated index worker returned an invalid message"
	workerUnsupportedConfig            = "indexprep: isolated worker cannot serialize the configured build identity provider"
	workerConfigEncode                 = "indexprep: encode worker request: %w"
	workerConfigDecode                 = "indexprep: decode worker request: %w"
	workerProtocolWrite                = "indexprep: write worker protocol: %w"
	workerProtocolRead                 = "indexprep: read worker protocol: %w"
	workerStart                        = "indexprep: start isolated worker: %w"
	workerWait                         = "indexprep: wait for isolated worker: %w"
	workerExit                         = "indexprep: isolated worker failed: %w"
)

var (
	ErrWorkerResourceLimit           = errors.New("indexprep: operating system worker resource limit reached")
	ErrWorkerProcessFailure          = errors.New("indexprep: isolated worker process failed")
	ErrHardResourceLimitsUnsupported = errors.New("indexprep: hard worker resource limits are unsupported on this platform")
	ErrWorkerProcessUnsupported      = errors.New("indexprep: isolated worker processes are unsupported on this platform")
)

// WorkerOptions configures isolation, optional OS hard limits, and the worker-only Go soft memory budget.
type WorkerOptions struct {
	Enabled                bool
	CPUPercent             uint32
	MemoryCommitLimitBytes uint64
	// GoMemorySoftLimitBytes controls Go runtime memory pacing only in the child. Zero leaves it unchanged.
	GoMemorySoftLimitBytes int64
}

// WorkerResourceUsage reports job-wide committed memory observed by the operating system.
type WorkerResourceUsage struct {
	Isolated               bool   `json:"isolated"`
	CPUPercent             uint32 `json:"cpu_percent,omitempty"`
	MemoryCommitLimitBytes uint64 `json:"memory_commit_limit_bytes,omitempty"`
	GoMemorySoftLimitBytes int64  `json:"go_memory_soft_limit_bytes,omitempty"`
	PeakJobCommitBytes     uint64 `json:"peak_job_commit_bytes,omitempty"`
}

type workerWriteCloser interface {
	Write([]byte) (int, error)
	Close() error
}

type workerReadCloser interface {
	Read([]byte) (int, error)
	Close() error
}

type workerRequest struct {
	Action                 string          `json:"action"`
	Root                   string          `json:"root"`
	OutputPath             string          `json:"output_path"`
	Staging                StagingMode     `json:"staging,omitempty"`
	SourcePath             string          `json:"source_path,omitempty"`
	GoMemorySoftLimitBytes int64           `json:"go_memory_soft_limit_bytes,omitempty"`
	TimeoutNanoseconds     int64           `json:"timeout_nanoseconds"`
	MaxSQLiteConnections   int             `json:"max_sqlite_connections"`
	SQLitePageCacheBytes   int64           `json:"sqlite_page_cache_bytes"`
	IndexConfig            json.RawMessage `json:"index_config"`
	ManifestBuildIdentity  bool            `json:"manifest_build_identity"`
}

type workerFrame struct {
	Type              string               `json:"type"`
	Progress          *indexprogress.Event `json:"progress,omitempty"`
	ProgressElapsedMS int64                `json:"progress_elapsed_ms,omitempty"`
	Result            *Result              `json:"result,omitempty"`
	Error             string               `json:"error,omitempty"`
	IndexTimeout      bool                 `json:"index_timeout,omitempty"`
}

type workerExecutionKey struct {
	operation string
	execution int
}

type workerExecutionState struct {
	event   indexprogress.Event
	started time.Time
}

type workerIndexConfig struct {
	MaxWorkers                   int
	MaxFileSize                  int64
	MaxExtractMillis             int64
	ExcludePatterns              []string
	OverrideBuiltinExclusions    bool
	ExcludeTests                 bool
	RepoPrefix                   string
	WorkspaceID                  string
	RuntimeEnvironment           basetypes.RuntimeEnvironment
	EnableFuncShape              bool
	EnableTypeShape              bool
	EnableConstants              bool
	EnableConcurrency            bool
	EnablePubSub                 bool
	DisableValueFlow             bool
	ParserOptions                pipeline.ExtractOptions
	CrashIsolation               bool
	EnableLSP                    bool
	EnableTSTypes                bool
	EnableGoAnalysis             bool
	EnableStdlibCallableFallback bool
	RouteMapMode                 string
	EnableSemanticPhase          bool
	EnableSCIP                   bool
	HTTPClientAliases            []string
	FriendProjects               map[string][]string
}

func workerConfigFromIndex(config indexer.IndexConfig) workerIndexConfig {
	return workerIndexConfig{MaxWorkers: config.MaxWorkers, MaxFileSize: config.MaxFileSize,
		MaxExtractMillis: config.MaxExtractMillis, ExcludePatterns: config.ExcludePatterns,
		OverrideBuiltinExclusions: config.OverrideBuiltinExclusions, ExcludeTests: config.ExcludeTests,
		RepoPrefix: config.RepoPrefix, WorkspaceID: config.WorkspaceID, RuntimeEnvironment: config.RuntimeEnvironment,
		EnableFuncShape: config.EnableFuncShape, EnableTypeShape: config.EnableTypeShape,
		EnableConstants: config.EnableConstants, EnableConcurrency: config.EnableConcurrency, EnablePubSub: config.EnablePubSub,
		DisableValueFlow: config.DisableValueFlow, ParserOptions: config.ParserOptions,
		CrashIsolation: config.CrashIsolation,
		EnableLSP:      config.EnableLSP, EnableTSTypes: config.EnableTSTypes, EnableGoAnalysis: config.EnableGoAnalysis,
		EnableStdlibCallableFallback: config.EnableStdlibCallableFallback, RouteMapMode: config.RouteMapMode,
		EnableSemanticPhase: config.EnableSemanticPhase, EnableSCIP: config.EnableSCIP,
		HTTPClientAliases: config.HTTPClientAliases, FriendProjects: config.FriendProjects}
}

func (config workerIndexConfig) indexConfig() indexer.IndexConfig {
	return indexer.IndexConfig{MaxWorkers: config.MaxWorkers, MaxFileSize: config.MaxFileSize,
		MaxExtractMillis: config.MaxExtractMillis, ExcludePatterns: config.ExcludePatterns,
		OverrideBuiltinExclusions: config.OverrideBuiltinExclusions, ExcludeTests: config.ExcludeTests,
		RepoPrefix: config.RepoPrefix, WorkspaceID: config.WorkspaceID, RuntimeEnvironment: config.RuntimeEnvironment,
		EnableFuncShape: config.EnableFuncShape, EnableTypeShape: config.EnableTypeShape,
		EnableConstants: config.EnableConstants, EnableConcurrency: config.EnableConcurrency, EnablePubSub: config.EnablePubSub,
		DisableValueFlow: config.DisableValueFlow, ParserOptions: config.ParserOptions,
		CrashIsolation: config.CrashIsolation,
		EnableLSP:      config.EnableLSP, EnableTSTypes: config.EnableTSTypes, EnableGoAnalysis: config.EnableGoAnalysis,
		EnableStdlibCallableFallback: config.EnableStdlibCallableFallback, RouteMapMode: config.RouteMapMode,
		EnableSemanticPhase: config.EnableSemanticPhase, EnableSCIP: config.EnableSCIP,
		HTTPClientAliases: config.HTTPClientAliases, FriendProjects: config.FriendProjects}
}

// WorkerOptionsFromEnvironment parses explicit process and resource settings.
func WorkerOptionsFromEnvironment() (WorkerOptions, error) {
	options, err := parseWorkerOptions(os.Getenv(WorkerProcessEnvironment), os.Getenv(WorkerCPUPercentEnvironment), os.Getenv(WorkerCommitBytesEnvironment))
	if err != nil {
		return WorkerOptions{}, err
	}
	if raw := strings.TrimSpace(os.Getenv(WorkerGoMemorySoftBytesEnvironment)); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return WorkerOptions{}, fmt.Errorf("%s must be a positive byte count", WorkerGoMemorySoftBytesEnvironment)
		}
		options.GoMemorySoftLimitBytes = value
	}
	return normalizeWorkerOptions(options)
}

func parseWorkerOptions(isolated, cpuPercent, commitBytes string) (WorkerOptions, error) {
	options := WorkerOptions{}
	if strings.TrimSpace(isolated) != "" {
		enabled, err := strconv.ParseBool(strings.TrimSpace(isolated))
		if err != nil {
			return WorkerOptions{}, fmt.Errorf("%s must be a boolean: %w", WorkerProcessEnvironment, err)
		}
		options.Enabled = enabled
	}
	if strings.TrimSpace(cpuPercent) != "" {
		value, err := strconv.ParseUint(strings.TrimSpace(cpuPercent), 10, 32)
		if err != nil || value == 0 || value > 100 {
			return WorkerOptions{}, fmt.Errorf("%s must be an integer from 1 through 100", WorkerCPUPercentEnvironment)
		}
		options.CPUPercent = uint32(value)
		options.Enabled = true
	}
	if strings.TrimSpace(commitBytes) != "" {
		value, err := strconv.ParseUint(strings.TrimSpace(commitBytes), 10, 64)
		if err != nil || value == 0 {
			return WorkerOptions{}, fmt.Errorf("%s must be a positive byte count", WorkerCommitBytesEnvironment)
		}
		options.MemoryCommitLimitBytes = value
		options.Enabled = true
	}
	return options, nil
}

func normalizeWorkerOptions(options WorkerOptions) (WorkerOptions, error) {
	if options.CPUPercent > 100 {
		return WorkerOptions{}, errors.New("indexprep: worker CPU hard cap must be between 1 and 100 percent")
	}
	if options.GoMemorySoftLimitBytes < 0 || (options.GoMemorySoftLimitBytes > 0 && options.MemoryCommitLimitBytes > 0 && uint64(options.GoMemorySoftLimitBytes) >= options.MemoryCommitLimitBytes) {
		return WorkerOptions{}, errors.New("indexprep: worker Go soft memory budget must be non-negative and below the OS hard memory limit when both are configured")
	}
	if options.CPUPercent > 0 || options.MemoryCommitLimitBytes > 0 || options.GoMemorySoftLimitBytes > 0 {
		options.Enabled = true
	}
	return options, nil
}

// GenerateWithWorker generates an index in an isolated process when options enable it.
func GenerateWithWorker(ctx context.Context, request Request, options WorkerOptions) (Result, error) {
	var err error
	options, err = normalizeWorkerOptions(options)
	if err != nil {
		return Result{}, err
	}
	if !options.Enabled {
		return Generate(ctx, request)
	}
	return runWorker(ctx, request, options, workerGenerate, "")
}

// UpdateWithWorker copies and updates an index in the isolated process when enabled.
func UpdateWithWorker(ctx context.Context, request Request, sourcePath string, options WorkerOptions) (Result, error) {
	if err := validateStaging(request.Staging, true); err != nil {
		return Result{}, err
	}
	var err error
	options, err = normalizeWorkerOptions(options)
	if err != nil {
		return Result{}, err
	}
	_, outputPath, err := preparationPaths(request)
	if err != nil {
		return Result{}, err
	}
	request.OutputPath = outputPath
	if !options.Enabled {
		if err := CopyExistingIndex(ctx, sourcePath, request.OutputPath); err != nil {
			return Result{}, err
		}
		return Update(ctx, request)
	}
	if strings.TrimSpace(sourcePath) == "" {
		return Result{}, errors.New("indexprep: update source path is required")
	}
	return runWorker(ctx, request, options, workerUpdate, sourcePath)
}

// CopyExistingIndex copies a closed graph artifact while preserving its index instance.
func CopyExistingIndex(ctx context.Context, sourcePath, destinationPath string) error {
	return copyExistingIndex(ctx, sourcePath, destinationPath, false)
}

// copyExistingIndex copies into an exclusive destination and optionally makes it owner-writable.
func copyExistingIndex(ctx context.Context, sourcePath, destinationPath string, writable bool) error {
	if ctx == nil {
		return errors.New("indexprep: copy context is required")
	}
	entered := false
	err := graph_sqlite.WithIndexFileGuard(ctx, sourcePath, func() error {
		entered = true
		return copyIndexUnderGuard(ctx, sourcePath, destinationPath, writable)
	})
	if !entered && errors.Is(err, os.ErrPermission) {
		// A read-only deployment can use SQLite's coherent snapshot without writing a lock file.
		return copyIndexWithBackup(ctx, sourcePath, destinationPath, writable)
	}
	return err
}

// copyIndexUnderGuard uses the existing byte-copy path for sealed files and SQLite backup for live WAL.
func copyIndexUnderGuard(ctx context.Context, sourcePath, destinationPath string, writable bool) (err error) {
	if err := ValidateArtifactReady(ctx, sourcePath); err != nil {
		wal, walErr := os.Stat(sourcePath + "-wal")
		journal, journalErr := os.Stat(sourcePath + "-journal")
		if walErr == nil && wal.Size() > 0 && (errors.Is(journalErr, os.ErrNotExist) || journalErr == nil && journal.Size() == 0) {
			return copyIndexWithBackup(ctx, sourcePath, destinationPath, writable)
		}
		return err
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	absoluteSource, sourceErr := filepath.Abs(sourcePath)
	absoluteDestination, destinationErr := filepath.Abs(destinationPath)
	if sourceErr != nil {
		return sourceErr
	}
	if destinationErr != nil {
		return destinationErr
	}
	if absoluteSource == absoluteDestination {
		return errors.New("indexprep: source and staged index paths are identical")
	}
	if destinationInfo, statErr := os.Stat(destinationPath); statErr == nil && os.SameFile(info, destinationInfo) {
		return errors.New("indexprep: source and staged index refer to the same file")
	} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if err := checkStagingSidecars(destinationPath); err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if writable {
		mode |= 0o200
	}
	destination, err := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, destination.Close()) }()
	buffer := make([]byte, 128*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		count, readErr := source.Read(buffer)
		if count > 0 {
			written, writeErr := destination.Write(buffer[:count])
			if writeErr != nil {
				return writeErr
			}
			if written != count {
				return io.ErrShortWrite
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return destination.Sync()
}

// RunWorkerMode handles the private worker command before an application parses its own flags.
func RunWorkerMode(arguments []string, stdin io.Reader, stdout io.Writer) (bool, error) {
	if len(arguments) == 0 || arguments[0] != WorkerModeArgument {
		return false, nil
	}
	if len(arguments) != 1 {
		return true, errors.New("indexprep: invalid isolated worker arguments")
	}
	var input workerRequest
	decoder := json.NewDecoder(stdin)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		encoder := json.NewEncoder(stdout)
		if writeErr := encoder.Encode(workerFrame{Type: workerError, Error: fmt.Errorf(workerConfigDecode, err).Error()}); writeErr != nil {
			return true, fmt.Errorf(workerProtocolWrite, writeErr)
		}
		return true, nil
	}
	request, err := decodeWorkerRequest(input)
	if err != nil {
		_ = json.NewEncoder(stdout).Encode(workerFrame{Type: workerError, Error: err.Error()})
		return true, nil
	}
	encoder := json.NewEncoder(stdout)
	if input.GoMemorySoftLimitBytes < 0 {
		return writeWorkerError(encoder, errors.New("indexprep: invalid worker Go soft memory budget"))
	}
	if input.GoMemorySoftLimitBytes > 0 {
		previous := debug.SetMemoryLimit(input.GoMemorySoftLimitBytes)
		defer debug.SetMemoryLimit(previous)
	}
	var encodeMu sync.Mutex
	var encodeErr error
	request.IndexConfig.Progress = func(event indexprogress.Event) {
		encodeMu.Lock()
		defer encodeMu.Unlock()
		if encodeErr == nil {
			encodeErr = encoder.Encode(workerFrame{Type: workerProgress, Progress: &event, ProgressElapsedMS: event.Elapsed.Milliseconds()})
		}
	}
	var result Result
	if input.Action == workerUpdate {
		if err := CopyExistingIndex(context.Background(), input.SourcePath, request.OutputPath); err != nil {
			return writeWorkerError(encoder, err)
		}
		result, err = Update(context.Background(), request)
	} else if input.Action == workerGenerate {
		result, err = Generate(context.Background(), request)
	} else {
		return writeWorkerError(encoder, errors.New("indexprep: unsupported isolated worker action"))
	}
	encodeMu.Lock()
	defer encodeMu.Unlock()
	if encodeErr != nil {
		return true, fmt.Errorf(workerProtocolWrite, encodeErr)
	}
	if err != nil {
		if writeErr := encoder.Encode(workerFrame{Type: workerError, Error: err.Error(), IndexTimeout: errors.Is(err, ErrIndexTimeout)}); writeErr != nil {
			return true, fmt.Errorf(workerProtocolWrite, writeErr)
		}
		return true, nil
	}
	if writeErr := encoder.Encode(workerFrame{Type: workerResult, Result: &result}); writeErr != nil {
		return true, fmt.Errorf(workerProtocolWrite, writeErr)
	}
	return true, nil
}

func runWorker(ctx context.Context, request Request, options WorkerOptions, action, sourcePath string) (result Result, err error) {
	if ctx == nil {
		return Result{}, errors.New("indexprep: worker context is required")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	input, err := encodeWorkerRequest(request, action, sourcePath)
	if err != nil {
		return Result{}, err
	}
	input.GoMemorySoftLimitBytes = options.GoMemorySoftLimitBytes
	executable, err := os.Executable()
	if err != nil {
		return Result{}, fmt.Errorf("indexprep: locate worker executable: %w", err)
	}
	handle, err := startWorkerProcess(executable, []string{WorkerModeArgument}, options)
	if err != nil {
		return Result{}, fmt.Errorf(workerStart, err)
	}
	defer func() {
		handle.close()
		err = errors.Join(err, handle.cleanupError())
	}()
	publisher := request.IndexConfig.ProgressPublisher
	if publisher == nil {
		publisher = indexprogress.NewPublisher(request.IndexConfig.Progress)
	}
	workerOperation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationIndexWorker, indexprogress.UnitOperations, 1, 0)
	if err := json.NewEncoder(handle.stdin).Encode(input); err != nil {
		_ = handle.stdin.Close()
		handle.terminate()
		_ = handle.wait()
		workerOperation.Finish(err, 0)
		return Result{}, fmt.Errorf(workerProtocolWrite, err)
	}
	if err := handle.stdin.Close(); err != nil {
		handle.stdin = nil
		handle.terminate()
		_ = handle.wait()
		workerOperation.Finish(err, 0)
		return Result{}, fmt.Errorf(workerProtocolWrite, err)
	}
	handle.stdin = nil
	watchDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			handle.terminate()
		case <-watchDone:
		}
	}()
	frame, activeWorkerOperations, readErr := readWorkerFrames(handle.stdout, publisher)
	close(watchDone)
	waitErr := handle.wait()
	if err := handle.closePipes(); err != nil {
		waitErr = errors.Join(waitErr, err)
	}
	if ctx.Err() != nil {
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateCancelled)
		workerOperation.Finish(ctx.Err(), 0)
		return Result{Worker: workerUsage(options, handle)}, ctx.Err()
	}
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
		workerOperation.Finish(readErr, 0)
		return Result{Worker: workerUsage(options, handle)}, fmt.Errorf(workerProtocolRead, readErr)
	}
	if frame == nil {
		if handle.hitMemoryLimit(options) {
			finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
			limitErr := newWorkerResourceLimit(options, handle.peakCommitBytes())
			workerOperation.Finish(limitErr, 0)
			return Result{Worker: workerUsage(options, handle)}, limitErr
		}
		if waitErr != nil {
			finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
			workerOperation.Finish(waitErr, 0)
			return Result{Worker: workerUsage(options, handle)}, fmt.Errorf(workerExit, errors.Join(ErrWorkerProcessFailure, waitErr))
		}
		unexpected := errors.New(workerUnexpectedExit)
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
		workerOperation.Finish(unexpected, 0)
		return Result{Worker: workerUsage(options, handle)}, unexpected
	}
	if frame.Type == workerError {
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
		workerErr := errors.New(frame.Error)
		if frame.IndexTimeout {
			workerErr = errors.Join(ErrIndexTimeout, workerErr)
		}
		workerOperation.Finish(workerErr, 0)
		return Result{Worker: workerUsage(options, handle)}, workerErr
	}
	if frame.Type != workerResult || frame.Result == nil {
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
		invalid := errors.New(workerInvalidFrame)
		workerOperation.Finish(invalid, 0)
		return Result{Worker: workerUsage(options, handle)}, invalid
	}
	if waitErr != nil {
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
		workerOperation.Finish(waitErr, 0)
		return Result{Worker: workerUsage(options, handle)}, fmt.Errorf(workerExit, waitErr)
	}
	result = *frame.Result
	if len(activeWorkerOperations) > 0 {
		finishWorkerOperations(publisher, activeWorkerOperations, indexprogress.StateFailed)
		invalid := errors.New(workerInvalidFrame)
		workerOperation.Finish(invalid, 0)
		return Result{Worker: workerUsage(options, handle)}, invalid
	}
	result.Worker = workerUsage(options, handle)
	workerOperation.Finish(nil, 1)
	return result, nil
}

func workerUsage(options WorkerOptions, handle *workerHandle) *WorkerResourceUsage {
	return &WorkerResourceUsage{Isolated: true, CPUPercent: options.CPUPercent,
		MemoryCommitLimitBytes: options.MemoryCommitLimitBytes, GoMemorySoftLimitBytes: options.GoMemorySoftLimitBytes, PeakJobCommitBytes: handle.peakCommitBytes()}
}

func encodeWorkerRequest(request Request, action, sourcePath string) (workerRequest, error) {
	config := request.IndexConfig
	manifestProvider := false
	switch config.BuildIdentityProvider.(type) {
	case nil:
	case *buildidentity.ManifestProvider:
		manifestProvider = true
	default:
		return workerRequest{}, errors.New(workerUnsupportedConfig)
	}
	encodedConfig, err := json.Marshal(workerConfigFromIndex(config))
	if err != nil {
		return workerRequest{}, fmt.Errorf(workerConfigEncode, err)
	}
	return workerRequest{Action: action, Root: request.Root, OutputPath: request.OutputPath, SourcePath: sourcePath,
		Staging:            request.Staging,
		TimeoutNanoseconds: int64(request.Timeout), MaxSQLiteConnections: request.MaxSQLiteConnections,
		SQLitePageCacheBytes: request.SQLitePageCacheBytes, IndexConfig: encodedConfig,
		ManifestBuildIdentity: manifestProvider}, nil
}

func decodeWorkerRequest(input workerRequest) (Request, error) {
	if err := validateStaging(input.Staging, input.Action == workerUpdate); err != nil {
		return Request{}, err
	}
	var wireConfig workerIndexConfig
	if err := json.Unmarshal(input.IndexConfig, &wireConfig); err != nil {
		return Request{}, fmt.Errorf(workerConfigDecode, err)
	}
	config := wireConfig.indexConfig()
	if input.ManifestBuildIdentity {
		config.BuildIdentityProvider = buildidentity.NewManifestProvider()
	}
	return Request{Root: input.Root, OutputPath: input.OutputPath, Timeout: time.Duration(input.TimeoutNanoseconds),
		Staging:              input.Staging,
		MaxSQLiteConnections: input.MaxSQLiteConnections, SQLitePageCacheBytes: input.SQLitePageCacheBytes, IndexConfig: config}, nil
}

func readWorkerFrames(reader io.Reader, publisher *indexprogress.Publisher) (*workerFrame, map[workerExecutionKey]workerExecutionState, error) {
	decoder := json.NewDecoder(reader)
	var final *workerFrame
	active := make(map[workerExecutionKey]workerExecutionState)
	for {
		var frame workerFrame
		if err := decoder.Decode(&frame); err != nil {
			if errors.Is(err, io.EOF) {
				return final, active, io.EOF
			}
			return final, active, err
		}
		switch frame.Type {
		case workerProgress:
			if frame.Progress == nil {
				return final, active, errors.New(workerInvalidFrame)
			}
			event := *frame.Progress
			event.Elapsed = time.Duration(frame.ProgressElapsedMS) * time.Millisecond
			key := workerExecutionKey{operation: event.Operation, execution: event.Execution}
			switch event.State {
			case indexprogress.StateStarted:
				active[key] = workerExecutionState{event: event, started: time.Now()}
			case indexprogress.StateRunning:
				state := active[key]
				state.event = event
				if state.started.IsZero() {
					state.started = time.Now()
				}
				active[key] = state
			case indexprogress.StateCompleted, indexprogress.StateFailed, indexprogress.StateCancelled:
				delete(active, key)
			}
			publisher.Forward(event)
		case workerResult, workerError:
			final = &frame
		default:
			return final, active, errors.New(workerInvalidFrame)
		}
	}
}

func finishWorkerOperations(publisher *indexprogress.Publisher, active map[workerExecutionKey]workerExecutionState, state indexprogress.State) {
	keys := make([]workerExecutionKey, 0, len(active))
	for key := range active {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].operation == keys[j].operation {
			return keys[i].execution < keys[j].execution
		}
		return keys[i].operation < keys[j].operation
	})
	for _, key := range keys {
		operation := active[key]
		event := operation.event
		event.State = state
		if !operation.started.IsZero() {
			elapsed := time.Since(operation.started)
			if event.Elapsed > elapsed {
				elapsed = event.Elapsed
			}
			event.Elapsed = elapsed
		}
		publisher.Forward(event)
	}
}

func writeWorkerError(encoder *json.Encoder, err error) (bool, error) {
	if writeErr := encoder.Encode(workerFrame{Type: workerError, Error: err.Error(), IndexTimeout: errors.Is(err, ErrIndexTimeout)}); writeErr != nil {
		return true, fmt.Errorf(workerProtocolWrite, writeErr)
	}
	return true, nil
}

func newWorkerResourceLimit(options WorkerOptions, peakBytes uint64) error {
	return fmt.Errorf("%w: peak job committed memory %d bytes; limit %d bytes", ErrWorkerResourceLimit, peakBytes, options.MemoryCommitLimitBytes)
}

// copyIndexWithBackup preserves the source ownership mode and checks exclusive destination admission.
func copyIndexWithBackup(ctx context.Context, source, destination string, writable bool) error {
	if err := checkStagingSidecars(destination); err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if err := graph_sqlite.CopyIndexSnapshot(ctx, source, destination); err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if writable {
		mode |= 0o200
	}
	if err := os.Chmod(destination, mode); err != nil {
		return errors.Join(err, os.Remove(destination))
	}
	return nil
}
