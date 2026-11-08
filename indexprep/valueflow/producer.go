// Package valueflow produces bounded native query overlays using the index preparation pipeline.
package valueflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/indexprep"
)

const (
	temporaryIndexPattern = "codeindex-value-flow-*"
	temporaryIndexName    = "overlay.sqlite"
	walSuffix             = "-wal"
	sharedMemorySuffix    = "-shm"
)

// Producer owns deterministic extraction settings, without audit or model dependencies.
type Producer struct {
	Root             string
	IncludeTestFiles bool
}

// IndexRequest translates selected callables and every parser expansion limit to native indexing.
func (producer Producer) IndexRequest(build enrichment.BuildRequest, path string) indexprep.Request {
	request := indexprep.DefaultRequest(producer.Root)
	request.OutputPath = path
	request.IndexConfig.ExcludeTests = !producer.IncludeTestFiles
	request.IndexConfig.EnableLSP, request.IndexConfig.EnableSCIP = false, false
	for _, candidate := range enrichment.NormalizeFullValueFlowCandidates(build.Candidates) {
		request.IndexConfig.FullValueFlowCandidates = append(request.IndexConfig.FullValueFlowCandidates, candidate.FunctionID)
	}
	budget := enrichment.NormalizeFullValueFlowBudget(build.Budget)
	options := &request.IndexConfig.ParserOptions
	options.MaxFullValueFlowEdges = budget.MaxValueFlowEdges
	options.MaxFullValueFlowCandidates = budget.MaxCandidates
	options.MaxFullValueFlowComplexity = budget.MaxFunctionComplexity
	options.MaxFullValueFlowLoopDepth = budget.MaxLoopDepth
	return request
}

// Produce extracts detached native facts and reports every temporary resource cleanup failure.
func (producer Producer) Produce(ctx context.Context, build enrichment.BuildRequest) (facts *graphquery.EnrichedFactSet, resultErr error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp("", temporaryIndexPattern)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(directory, temporaryIndexName)
	defer func() {
		resultErr = errors.Join(resultErr, removeIndex(path), os.Remove(directory))
		if resultErr != nil {
			facts = nil
		}
	}()
	generated, err := indexprep.Generate(ctx, producer.IndexRequest(build, path))
	if err != nil {
		return nil, err
	}
	store, err := graph_sqlite.OpenReadOnlyValidated(generated.Path)
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, store.Close()) }()
	return Collect(ctx, store, build.Candidates)
}

// removeIndex removes only files owned by this extraction, preserving unexpected entries as errors.
func removeIndex(path string) error {
	var result error
	for _, candidate := range []string{path, path + walSuffix, path + sharedMemorySuffix} {
		if err := os.Remove(candidate); err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, err)
		}
	}
	return result
}

var _ enrichment.Producer = Producer{}
