// Package indexprep owns explicit SQLite index generation, refresh and validation.
package indexprep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
)

const (
	// DefaultFileName is the standard persisted index name for a repository.
	DefaultFileName = "codeindex.sqlite"
	// DefaultTimeout bounds ordinary repository preparation.
	DefaultTimeout = 30 * time.Minute
	// DefaultWorkerCount preserves the production preparation concurrency.
	DefaultWorkerCount   = 4
	rootRequiredError    = "indexprep: source root is required"
	resolveRootError     = "indexprep: resolve root: %w"
	inspectRootError     = "indexprep: inspect root: %w"
	rootDirectoryError   = "indexprep: root must be a directory: %s"
	inspectIndexError    = "indexprep: inspect existing index: %w"
	createDirectoryError = "indexprep: create output directory: %w"
	openStoreError       = "indexprep: open sqlite store: %w"
	closeStoreError      = "indexprep: close sqlite store: %w"
	closeRegistryError   = "indexprep: close parser registry: %w"
	createIndexerError   = "indexprep: create indexer: %w"
	closeIndexerError    = "indexprep: close indexer: %w"
	buildError           = "indexprep: index source: %w"
	updateError          = "indexprep: refresh source: %w"
	checkpointError      = "indexprep: checkpoint sqlite store: %w"
)

// Request describes an explicit writer operation; callers retain staging and publication ownership.
// IndexConfig must be selected by the composition root, normally from indexer.DefaultConfig.
type Request struct {
	Root        string
	OutputPath  string
	IndexConfig indexer.IndexConfig
	Timeout     time.Duration
}

// Result preserves indexing diagnostics rather than treating a generated file as proof of completeness.
type Result struct {
	Path  string
	Index *indexer.IndexResult
}

// DefaultRequest selects the native index defaults used by ordinary repository preparation.
func DefaultRequest(root string) Request {
	config := indexer.DefaultConfig()
	config.MaxWorkers, config.ExcludeTests = DefaultWorkerCount, true
	return Request{Root: root, IndexConfig: config, Timeout: DefaultTimeout}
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
	if request.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, request.Timeout)
		defer cancel()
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
	store, err := graph_sqlite.Open(path)
	if err != nil {
		return Result{}, fmt.Errorf(openStoreError, err)
	}
	defer func() { err = joinCloseError(err, store.Close(), closeStoreError) }()
	if update {
		if err := validateStore(ctx, store); err != nil {
			return Result{}, err
		}
	}
	config := indexer.ApplyFullValueFlowCandidates(request.IndexConfig, request.IndexConfig.FullValueFlowCandidates)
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
	if err := store.CheckpointWAL(); err != nil {
		return result, fmt.Errorf(checkpointError, err)
	}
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
