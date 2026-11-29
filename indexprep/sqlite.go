// Package indexprep owns explicit SQLite index generation, refresh and validation.
package indexprep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprogress"
)

const (
	// DefaultFileName is the standard persisted index name for a repository.
	DefaultFileName = "codeindex.sqlite"
	// DefaultTimeout bounds ordinary repository preparation.
	DefaultTimeout = 30 * time.Minute
	// DefaultWorkerCount preserves the production preparation concurrency.
	DefaultWorkerCount = 4
	// DefaultSQLitePageCacheBytes bounds the page cache shared by the indexer's SQLite connections.
	DefaultSQLitePageCacheBytes int64 = 8 << 20
	rootRequiredError                 = "indexprep: source root is required"
	resolveRootError                  = "indexprep: resolve root: %w"
	inspectRootError                  = "indexprep: inspect root: %w"
	rootDirectoryError                = "indexprep: root must be a directory: %s"
	inspectIndexError                 = "indexprep: inspect existing index: %w"
	createDirectoryError              = "indexprep: create output directory: %w"
	openStoreError                    = "indexprep: open sqlite store: %w"
	closeStoreError                   = "indexprep: close sqlite store: %w"
	closeRegistryError                = "indexprep: close parser registry: %w"
	createIndexerError                = "indexprep: create indexer: %w"
	closeIndexerError                 = "indexprep: close indexer: %w"
	buildError                        = "indexprep: index source: %w"
	updateError                       = "indexprep: refresh source: %w"
	checkpointError                   = "indexprep: checkpoint sqlite store: %w"
	privateStagingUpdateError         = "indexprep: private staging is only supported for new full indexes"
)

// ErrIndexTimeout identifies the preparation-owned deadline, distinct from a caller deadline.
var ErrIndexTimeout = errors.New("indexprep: index preparation deadline exceeded")

// Request describes an explicit writer operation; callers retain staging and publication ownership.
// IndexConfig must be selected by the composition root, normally from indexer.DefaultConfig.
type Request struct {
	Root        string
	OutputPath  string
	IndexConfig indexer.IndexConfig
	Timeout     time.Duration
	// PrivateStaging requires a new unpublished output file owned by the caller.
	// It allows transactional edge-index deferral during a full shadow transfer.
	PrivateStaging bool
	// MaxSQLiteConnections caps the indexer's read pool. Zero follows MaxWorkers.
	MaxSQLiteConnections int
	// SQLitePageCacheBytes is a per-connection SQLite page-cache soft budget.
	SQLitePageCacheBytes int64
}

// Result preserves indexing diagnostics rather than treating a generated file as proof of completeness.
type Result struct {
	Path   string
	Index  *indexer.IndexResult
	Worker *WorkerResourceUsage `json:"worker,omitempty"`
}

// DefaultRequest selects the native index defaults used by ordinary repository preparation.
func DefaultRequest(root string) Request {
	config := indexer.DefaultConfig()
	config.MaxWorkers, config.ExcludeTests = DefaultWorkerCount, true
	return Request{
		Root: root, IndexConfig: config, Timeout: DefaultTimeout,
		MaxSQLiteConnections: DefaultWorkerCount, SQLitePageCacheBytes: DefaultSQLitePageCacheBytes,
	}
}

// Generate builds an index without opening or replacing any query Session.
func Generate(ctx context.Context, request Request) (Result, error) {
	return prepare(ctx, request, false)
}

// Update refreshes an existing valid index and preserves the indexer's incremental diagnostics.
func Update(ctx context.Context, request Request) (Result, error) {
	return prepare(ctx, request, true)
}

// prepare runs one writer lifetime; indexer, registry and store close in reverse acquisition order.
func prepare(ctx context.Context, request Request, update bool) (result Result, err error) {
	if ctx == nil {
		return Result{}, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if update && request.PrivateStaging {
		return Result{}, errors.New(privateStagingUpdateError)
	}
	if request.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, request.Timeout, ErrIndexTimeout)
		defer cancel()
		defer func() {
			if errors.Is(err, context.DeadlineExceeded) && errors.Is(context.Cause(ctx), ErrIndexTimeout) {
				err = errors.Join(ErrIndexTimeout, err)
			}
		}()
	}
	root, path, err := preparationPaths(request)
	if err != nil {
		return Result{}, err
	}
	if update {
		if _, err := os.Stat(path); err != nil {
			return Result{}, fmt.Errorf(inspectIndexError, err)
		}
		if err := ValidateAnalysisContract(ctx, path); err != nil {
			return Result{}, err
		}
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Result{}, fmt.Errorf(createDirectoryError, err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	config := indexer.ApplyFullValueFlowCandidates(request.IndexConfig, request.IndexConfig.FullValueFlowCandidates)
	publisher := config.ProgressPublisher
	if publisher == nil {
		publisher = indexprogress.NewPublisher(config.Progress)
	}
	config.ProgressPublisher = publisher
	openOperation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationOpenIndex, indexprogress.UnitOperations, 1, 0)
	maxConnections := request.MaxSQLiteConnections
	if maxConnections <= 0 {
		maxConnections = config.MaxWorkers
		if maxConnections <= 0 {
			maxConnections = runtime.NumCPU()
		}
	}
	pageCacheBytes := request.SQLitePageCacheBytes
	if pageCacheBytes <= 0 {
		pageCacheBytes = DefaultSQLitePageCacheBytes
	}
	openStore := graph_sqlite.OpenWithOptions
	if request.PrivateStaging {
		openStore = graph_sqlite.OpenNewPrivateWithOptions
	}
	store, err := openStore(path, graph_sqlite.OpenOptions{
		MaxOpenConnections: maxConnections,
		PageCacheBytes:     pageCacheBytes,
	})
	if err != nil {
		openOperation.Finish(err, 0)
		return Result{}, fmt.Errorf(openStoreError, err)
	}
	openOperation.Finish(nil, 1)
	defer func() { err = joinCloseError(err, store.Close(), closeStoreError) }()
	if update {
		if err := validateStore(ctx, store); err != nil {
			return Result{}, err
		}
	}
	registry := indexer.NewRegistryWithOptions(config.ParserOptions)
	defer func() { err = joinCloseError(err, registry.Close(), closeRegistryError) }()
	idx, err := indexer.New(store, registry, config, nil)
	if err != nil {
		return Result{}, fmt.Errorf(createIndexerError, err)
	}
	defer func() { err = joinCloseError(err, idx.Close(), closeIndexerError) }()
	result.Path = path
	if update {
		result.Index, err = idx.ReindexCurrentFilesContext(ctx, root)
		if err != nil {
			return result, fmt.Errorf(updateError, err)
		}
	} else {
		result.Index, err = idx.IndexCtx(ctx, root)
		if err != nil {
			return result, fmt.Errorf(buildError, err)
		}
	}
	checkpoint := publisher.Start(indexprogress.PhasePublish, indexprogress.OperationCheckpoint, indexprogress.UnitOperations, 1, 0)
	if err := store.CheckpointWAL(); err != nil {
		checkpoint.Finish(err, 0)
		return result, fmt.Errorf(checkpointError, err)
	}
	checkpoint.Finish(nil, 1)
	return result, ctx.Err()
}

// preparationPaths resolves the input boundary without changing an existing index.
func preparationPaths(request Request) (string, string, error) {
	if strings.TrimSpace(request.Root) == "" {
		return "", "", errors.New(rootRequiredError)
	}
	root, err := filepath.Abs(request.Root)
	if err != nil {
		return "", "", fmt.Errorf(resolveRootError, err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", "", fmt.Errorf(inspectRootError, err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf(rootDirectoryError, root)
	}
	path := request.OutputPath
	if path == "" {
		path = filepath.Join(root, DefaultFileName)
	}
	return root, path, nil
}

// joinCloseError retains an operation error together with resource-release failures.
func joinCloseError(operation, closing error, format string) error {
	if closing == nil {
		return operation
	}
	return errors.Join(operation, fmt.Errorf(format, closing))
}
