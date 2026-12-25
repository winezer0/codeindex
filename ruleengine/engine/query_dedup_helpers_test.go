package engine

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	types "github.com/winezer0/codeindex/ruleengine/finding"
)

// mustDeduplicatePaths unwraps valid plans for primitive selection regressions.
func mustDeduplicatePaths(findings []*types.Finding, scheme chaindedup.QueryScheme) []*types.Finding {
	result, err := deduplicatePaths(context.Background(), findings, chaindedup.Options{Scheme: scheme}, nil)
	if err != nil {
		panic(err)
	}
	return result
}

// mustSelectFindings unwraps valid production plans for selection regressions.
func (e *Engine) mustSelectFindings(findings []*types.Finding) []*types.Finding {
	result, err := e.selectFindings(context.Background(), findings)
	if err != nil {
		panic(err)
	}
	return result
}
