package valueflow_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
)

// fixtureIndexRequest preserves the frozen parser and preparation settings through the native API.
func fixtureIndexRequest(root, path string, candidates []enrichment.FullValueFlowCandidate) indexprep.Request {
	request := indexprep.DefaultRequest(root)
	request.OutputPath = path
	request.IndexConfig.MaxWorkers = 1
	request.IndexConfig.EnableLSP, request.IndexConfig.EnableSCIP = false, false
	request.IndexConfig.CrashIsolation = false
	var ids []string
	for _, candidate := range enrichment.NormalizeFullValueFlowCandidates(candidates) {
		ids = append(ids, candidate.FunctionID)
	}
	request.IndexConfig = indexer.ApplyFullValueFlowCandidates(request.IndexConfig, ids)
	if len(ids) > 0 && request.IndexConfig.ParserOptions.MaxFullValueFlowCandidates <= 0 {
		request.IndexConfig.ParserOptions.MaxFullValueFlowCandidates = enrichment.DefaultFullValueFlowBudget().MaxCandidates
	}
	return request
}

// copyPreparationFixture copies authoritative fixture files and preserves the benchmark's original concatenation.
func copyPreparationFixture(tb testing.TB, root, name, source string, padding bool) {
	tb.Helper()
	fixture := filepath.Join("..", "..", "..", "vulndemo", "others", "full-value-flow", "index-preparation", name)
	entries, err := os.ReadDir(fixture)
	if err != nil {
		tb.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "padding.txt" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(fixture, entry.Name()))
		if err != nil {
			tb.Fatal(err)
		}
		if entry.Name() == source && padding {
			extra, err := os.ReadFile(filepath.Join(fixture, "padding.txt"))
			if err != nil {
				tb.Fatal(err)
			}
			content = append(append(content, '\n'), extra...)
		}
		if err := os.WriteFile(filepath.Join(root, entry.Name()), content, 0o600); err != nil {
			tb.Fatal(err)
		}
	}
}
