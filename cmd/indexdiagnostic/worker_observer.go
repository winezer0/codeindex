package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprogress"
)

const (
	workerMemoryDirectoryEnvironment = "CODEINDEX_DIAGNOSTIC_WORKER_MEMORY_DIR"
	workerMemoryPollInterval         = 250 * time.Millisecond
	workerMemoryHeaderLimit          = 512
	workerMemoryProgressLimit        = 64 << 10
	workerMemoryPhaseLimit           = 192
	workerMemorySubject              = "index_worker"
	workerMemoryProgressFrame        = "progress"
	workerMemoryStart                = "worker_start"
	workerMemoryReturn               = "worker_return"
	workerMemoryRequestReceived      = "worker_request_received"
	workerMemoryHighWater            = "job_new_high_water"
	workerMemorySamplesFile          = "worker.memory.jsonl"
	workerMemoryMetadataFile         = "worker.memory-metadata.json"
)

type workerJobMemory struct {
	Available           bool
	Pending             bool `json:",omitempty"`
	ObservedAtUTC       string
	PeakJobCommitBytes  uint64
	JobCommitLimitBytes uint64
	Error               string `json:",omitempty"`
}

type workerMemorySample struct {
	Subject                      string
	ProcessID                    int
	ObservedAtUTC                string
	SinceStartMS                 int64
	Reason                       string
	Phase                        string              `json:",omitempty"`
	Operation                    string              `json:",omitempty"`
	Execution                    int                 `json:",omitempty"`
	State                        indexprogress.State `json:",omitempty"`
	OperationElapsedMS           int64               `json:",omitempty"`
	MemStatsObservedAtUTC        string              `json:",omitempty"`
	ReadMemStatsMicros           int64               `json:",omitempty"`
	MemStats                     *runtime.MemStats   `json:",omitempty"`
	GCsSincePreviousMemorySample uint32              `json:",omitempty"`
	Job                          workerJobMemory
	PreviousJobObservationAtUTC  string `json:",omitempty"`
	PreviousJobPeakCommitBytes   uint64
	JobNewHighWater              bool
	HeapProfilePath              string `json:",omitempty"`
	HeapProfileStartedAtUTC      string `json:",omitempty"`
	HeapProfileFinishedAtUTC     string `json:",omitempty"`
	HeapProfileGCStart           uint32 `json:",omitempty"`
	HeapProfileGCEnd             uint32 `json:",omitempty"`
	HeapProfileWriteMicros       int64  `json:",omitempty"`
}

// workerMemoryObserver is private to the explicitly instrumented diagnostic executable.
type workerMemoryObserver struct {
	mu           sync.Mutex
	destination  io.Writer
	encoder      *json.Encoder
	queryJob     func() workerJobMemory
	readMemory   func(*runtime.MemStats)
	writeHeap    func(io.Writer) error
	started      time.Time
	directory    string
	pending      []byte
	frameType    string
	discard      bool
	boundaries   map[string]bool
	phaseCount   int
	sampleCount  int
	previousGC   uint32
	previousJob  workerJobMemory
	successJob   workerJobMemory
	highWater    uint64
	jobErrors    int
	lastJobError string
	jobReady     bool
	sampleError  error
}

type workerMemoryInput struct {
	source   io.Reader
	observer *workerMemoryObserver
}

// Read confirms the parent has assigned its Job before recording Job counters.
// The parent sends request bytes only after its AssignProcessToJobObject call succeeds.
func (input workerMemoryInput) Read(payload []byte) (int, error) {
	count, err := input.source.Read(payload)
	if count > 0 {
		input.observer.requestReceived()
	}
	return count, err
}

// requestReceived samples the first input boundary once, without changing request bytes.
func (observer *workerMemoryObserver) requestReceived() {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if !observer.jobReady {
		observer.jobReady = true
		observer.captureLocked(workerMemoryRequestReceived, indexprogress.Event{}, false)
	}
}

// runDiagnosticWorker adds no observer unless both the worker argument and directory are explicit.
func runDiagnosticWorker(arguments []string, stdin io.Reader, stdout io.Writer) (bool, error) {
	directory := os.Getenv(workerMemoryDirectoryEnvironment)
	if len(arguments) == 0 || arguments[0] != indexprep.WorkerModeArgument || directory == "" {
		return indexprep.RunWorkerMode(arguments, stdin, stdout)
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return true, fmt.Errorf("worker memory diagnostics: %w", err)
	}
	samples, err := createWorkerEvidence(directory, workerMemorySamplesFile)
	if err != nil {
		return true, fmt.Errorf("worker memory diagnostics: %w", err)
	}
	observer := &workerMemoryObserver{destination: stdout, encoder: json.NewEncoder(samples),
		queryJob: readWorkerJobMemory, readMemory: runtime.ReadMemStats, writeHeap: pprof.WriteHeapProfile,
		started: time.Now(), directory: directory, boundaries: make(map[string]bool)}
	observer.capture(workerMemoryStart, indexprogress.Event{}, false)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go observer.pollJob(stop, stopped)
	handled, workerErr := indexprep.RunWorkerMode(arguments, workerMemoryInput{source: stdin, observer: observer}, observer)
	close(stop)
	<-stopped
	observer.capture(workerMemoryReturn, indexprogress.Event{}, true)
	profileErr := errors.Join(observer.sampleError, samples.Close())
	metadata := map[string]any{
		"subject": workerMemorySubject, "pid": os.Getpid(), "go_version": runtime.Version(),
		"instrumented_run": true, "normal_performance_baseline": false,
		"forced_gc_by_observer": false, "mem_profile_rate": runtime.MemProfileRate,
		"poll_interval_ms": workerMemoryPollInterval.Milliseconds(), "samples": observer.sampleCount,
		"phase_samples": observer.phaseCount, "phase_sample_limit": workerMemoryPhaseLimit,
		"heap_scope":           "actual worker Go heap; natural GC only; profiles may lag up to two GC cycles",
		"job_scope":            "calling worker immediate Job, including its associated processes; cumulative committed-memory peak",
		"peak_timing":          "observed timestamps and preceding query bounds; not the instant or phase of the true peak",
		"sampling_cost":        "phase MemStats/heap writes and best-effort Job polling perturb this diagnostic run",
		"parent_scope":         "existing parent summary/heap retain their own process and post-GC boundaries",
		"startup_job_boundary": "Job queries begin after first request read; parent assigns resource Job before sending request",
		"worker_handled":       handled, "job_memory_available": observer.previousJob.Available,
		"job_query_errors": observer.jobErrors, "last_job_query_error": observer.lastJobError,
		"highest_observed_job_commit_bytes": observer.highWater,
	}
	if observer.previousJob.Error != "" {
		metadata["job_memory_error"] = observer.previousJob.Error
	}
	if profileErr != nil {
		metadata["observation_error"] = profileErr.Error()
	}
	meta, metaErr := createWorkerEvidence(directory, workerMemoryMetadataFile)
	if metaErr == nil {
		metaErr = errors.Join(json.NewEncoder(meta).Encode(metadata), meta.Close())
	}
	return handled, errors.Join(workerErr, profileErr, metaErr)
}

// createWorkerEvidence refuses to overwrite evidence from an earlier instrumented run.
func createWorkerEvidence(directory, name string) (*os.File, error) {
	return os.OpenFile(filepath.Join(directory, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

// Write forwards every byte before inspecting bounded progress frames; results are never buffered.
func (observer *workerMemoryObserver) Write(payload []byte) (int, error) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	count, err := observer.destination.Write(payload)
	if count > 0 {
		observer.observeBytes(payload[:count])
	}
	if err == nil && count != len(payload) {
		err = io.ErrShortWrite
	}
	return count, err
}

// observeBytes frames the byte stream without retaining result/error bodies.
func (observer *workerMemoryObserver) observeBytes(payload []byte) {
	for len(payload) > 0 {
		end := bytes.IndexByte(payload, '\n')
		segment := payload
		if end >= 0 {
			segment = payload[:end]
		}
		observer.observeSegment(segment)
		if end < 0 {
			return
		}
		if !observer.discard && observer.frameType == workerMemoryProgressFrame {
			observer.observeFrame(observer.pending)
		}
		observer.pending = observer.pending[:0]
		observer.frameType, observer.discard = "", false
		payload = payload[end+1:]
	}
}

// observeSegment bounds retained headers and progress payloads even across small writes.
func (observer *workerMemoryObserver) observeSegment(segment []byte) {
	if observer.discard {
		return
	}
	if observer.frameType == "" {
		count := min(len(segment), workerMemoryHeaderLimit-len(observer.pending))
		observer.pending = append(observer.pending, segment[:count]...)
		segment = segment[count:]
		kind, known, err := workerFrameType(observer.pending)
		if err != nil || (!known && len(observer.pending) >= workerMemoryHeaderLimit) {
			observer.discard = true
			observer.recordError(errors.Join(err, errors.New("worker memory diagnostics: invalid or oversized protocol header")))
			return
		}
		if !known {
			return
		}
		observer.frameType = kind
		if kind != workerMemoryProgressFrame {
			observer.discard, observer.pending = true, observer.pending[:0]
			return
		}
	}
	if len(observer.pending)+len(segment) > workerMemoryProgressLimit {
		observer.discard, observer.pending = true, observer.pending[:0]
		observer.recordError(errors.New("worker memory diagnostics: progress frame exceeds observation limit"))
		return
	}
	observer.pending = append(observer.pending, segment...)
}

// workerFrameType reads only the stable leading type field, including across partial writes.
func workerFrameType(prefix []byte) (string, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(prefix))
	start, err := decoder.Token()
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if start != json.Delim('{') {
		return "", false, errors.New("worker protocol frame is not an object")
	}
	name, err := decoder.Token()
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if name != "type" {
		return "", false, errors.New("worker protocol type is not the first field")
	}
	var kind string
	if err := decoder.Decode(&kind); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return "", false, nil
		}
		return "", false, err
	}
	return kind, true, nil
}

// observeFrame samples each selected execution's first observed start and terminal boundary.
func (observer *workerMemoryObserver) observeFrame(payload []byte) {
	var frame struct {
		Type              string               `json:"type"`
		Progress          *indexprogress.Event `json:"progress"`
		ProgressElapsedMS int64                `json:"progress_elapsed_ms"`
	}
	if err := json.Unmarshal(payload, &frame); err != nil {
		observer.recordError(err)
		return
	}
	if frame.Progress == nil || !workerMemorySelectedOperation(frame.Progress.Operation) {
		return
	}
	event := *frame.Progress
	event.Elapsed = time.Duration(frame.ProgressElapsedMS) * time.Millisecond
	reason := "operation_" + string(event.State)
	boundary := "end"
	switch event.State {
	case indexprogress.StateStarted, indexprogress.StateRunning:
		boundary = "start"
	case indexprogress.StateCompleted, indexprogress.StateFailed, indexprogress.StateCancelled:
	default:
		return
	}
	key := fmt.Sprintf("%s#%d/%s", event.Operation, event.Execution, boundary)
	if observer.boundaries[key] {
		return
	}
	if observer.phaseCount >= workerMemoryPhaseLimit {
		observer.recordError(errors.New("worker memory diagnostics: phase sample limit exceeded"))
		return
	}
	observer.boundaries[key] = true
	observer.phaseCount++
	observer.captureLocked(reason, event, event.State == indexprogress.StateCompleted && workerMemoryHeapOperation(event.Operation))
}

// workerMemorySelectedOperation excludes file-level events and repeated running heartbeats.
func workerMemorySelectedOperation(operation string) bool {
	if workerMemoryResolverOperation(operation) {
		return true
	}
	switch operation {
	case indexprogress.OperationParseFiles, indexprogress.OperationEnrichGraph,
		indexprogress.OperationSemantic, indexprogress.OperationContracts,
		indexprogress.OperationResolverPipeline, indexprogress.OperationPublishGraph,
		indexprogress.OperationAuditGraph, indexprogress.OperationBuildResolutionReport,
		indexprogress.OperationCheckpoint, indexprogress.OperationCompactDiagnostics:
		return true
	default:
		return false
	}
}

// workerMemoryHeapOperation captures consumer boundaries without forcing collection.
func workerMemoryHeapOperation(operation string) bool {
	return workerMemoryResolverOperation(operation) || operation == indexprogress.OperationParseFiles || operation == indexprogress.OperationEnrichGraph || operation == indexprogress.OperationResolverPipeline || operation == indexprogress.OperationPublishGraph || operation == indexprogress.OperationAuditGraph || operation == indexprogress.OperationCompactDiagnostics
}

// workerMemoryResolverOperation identifies passes that consume or replace intermediate facts.
func workerMemoryResolverOperation(operation string) bool {
	switch operation {
	case indexprogress.OperationResolveUnresolved, indexprogress.OperationMaterializeParams,
		indexprogress.OperationInferImplements, indexprogress.OperationBindBareNames,
		indexprogress.OperationRebindReceivers, indexprogress.OperationSynthesizeCalls,
		indexprogress.OperationResolvePostExternal, indexprogress.OperationRebindReceiverCalls,
		indexprogress.OperationNormalizeProvenance, indexprogress.OperationResolvePostRebind,
		indexprogress.OperationResolveBuiltins, indexprogress.OperationResolveCrossRepo,
		indexprogress.OperationResolveDynamicDispatch, indexprogress.OperationGuardCrossPackage,
		indexprogress.OperationFinalizeParams, indexprogress.OperationResolvePendingDataflow,
		indexprogress.OperationPostSemanticResolve, indexprogress.OperationNormalizePostSemantic,
		indexprogress.OperationFinalizeFlow:
		return true
	default:
		return false
	}
}

// capture serializes startup and return observations with progress and Job polling.
func (observer *workerMemoryObserver) capture(reason string, event indexprogress.Event, heap bool) {
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.captureLocked(reason, event, heap)
}

// captureLocked records natural GC state; Job and Go heap readings have separate observation times.
func (observer *workerMemoryObserver) captureLocked(reason string, event indexprogress.Event, heap bool) {
	started := time.Now()
	var mem runtime.MemStats
	observer.readMemory(&mem)
	memObserved := time.Now()
	sample := observer.jobSampleLocked(reason)
	sample.ObservedAtUTC = started.UTC().Format(time.RFC3339Nano)
	sample.Phase, sample.Operation, sample.Execution, sample.State = event.Phase, event.Operation, event.Execution, event.State
	sample.OperationElapsedMS = event.Elapsed.Milliseconds()
	sample.MemStats, sample.MemStatsObservedAtUTC, sample.ReadMemStatsMicros = &mem, memObserved.UTC().Format(time.RFC3339Nano), memObserved.Sub(started).Microseconds()
	sample.GCsSincePreviousMemorySample, observer.previousGC = mem.NumGC-observer.previousGC, mem.NumGC
	if heap {
		observer.captureHeapLocked(&sample)
	}
	observer.encodeLocked(sample)
}

// captureHeapLocked observes natural GC counters around a heap write without forcing a GC.
func (observer *workerMemoryObserver) captureHeapLocked(sample *workerMemorySample) {
	started := time.Now()
	name := fmt.Sprintf("worker.phase-%03d.heap.pprof", observer.sampleCount+1)
	sample.HeapProfilePath = filepath.Join(observer.directory, name)
	sample.HeapProfileStartedAtUTC, sample.HeapProfileGCStart = started.UTC().Format(time.RFC3339Nano), sample.MemStats.NumGC
	heap, err := createWorkerEvidence(observer.directory, name)
	if err == nil {
		err = errors.Join(observer.writeHeap(heap), heap.Close())
	}
	var after runtime.MemStats
	observer.readMemory(&after)
	sample.HeapProfileGCEnd = after.NumGC
	sample.HeapProfileFinishedAtUTC = time.Now().UTC().Format(time.RFC3339Nano)
	sample.HeapProfileWriteMicros = time.Since(started).Microseconds()
	observer.recordError(err)
}

// jobSampleLocked preserves successful observation bounds across unavailable or failed queries.
func (observer *workerMemoryObserver) jobSampleLocked(reason string) workerMemorySample {
	job := workerJobMemory{Pending: true, ObservedAtUTC: time.Now().UTC().Format(time.RFC3339Nano)}
	if observer.jobReady {
		job = observer.queryJob()
	}
	sample := workerMemorySample{Subject: workerMemorySubject, ProcessID: os.Getpid(),
		ObservedAtUTC: time.Now().UTC().Format(time.RFC3339Nano), SinceStartMS: time.Since(observer.started).Milliseconds(),
		Reason: reason, Job: job, PreviousJobObservationAtUTC: observer.successJob.ObservedAtUTC,
		PreviousJobPeakCommitBytes: observer.highWater,
		JobNewHighWater:            job.Available && job.PeakJobCommitBytes > observer.highWater}
	if job.Available {
		observer.successJob = job
		observer.highWater = max(observer.highWater, job.PeakJobCommitBytes)
	} else if !job.Pending {
		observer.jobErrors++
		observer.lastJobError = job.Error
	}
	observer.previousJob = job
	return sample
}

// pollJob never reads MemStats; cumulative counters retain peaks between best-effort polls.
func (observer *workerMemoryObserver) pollJob(stop <-chan struct{}, stopped chan<- struct{}) {
	defer close(stopped)
	ticker := time.NewTicker(workerMemoryPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			observer.mu.Lock()
			sample := observer.jobSampleLocked(workerMemoryHighWater)
			if sample.JobNewHighWater {
				observer.encodeLocked(sample)
			}
			observer.mu.Unlock()
		}
	}
}

// encodeLocked records observation failures separately from the worker's stdout protocol.
func (observer *workerMemoryObserver) encodeLocked(sample workerMemorySample) {
	observer.sampleCount++
	observer.recordError(observer.encoder.Encode(sample))
}

// recordError retains the first observation error without accumulating repeated failures.
func (observer *workerMemoryObserver) recordError(err error) {
	if observer.sampleError == nil && err != nil {
		observer.sampleError = err
	}
}
