package flowhttp

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
)

// mergeEquivalentFlowEntries exercises the entry-only plan without an implicit production pass.
func mergeEquivalentFlowEntries(paths []flowPath) []flowPath {
	return retainFlowPaths(paths, chaindedup.Options{Steps: []chaindedup.Step{chaindedup.StepEntries}})
}

// retainFlowPaths unwraps the ordered adapter for deterministic path-selection regressions.
func retainFlowPaths(paths []flowPath, options chaindedup.Options) []flowPath {
	result, err := deduplicateFlowPaths(context.Background(), paths, options, nil)
	if err != nil {
		panic(err)
	}
	return result
}
