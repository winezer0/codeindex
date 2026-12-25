package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestQueryPlansAreIndependentAndPreserveIncomplete proves defaults, empty overrides and frozen config ownership.
func TestQueryPlansAreIndependentAndPreserveIncomplete(t *testing.T) {
	long := nodeSequenceFinding("r", .8, "long", "a", "b", "c")
	short := nodeSequenceFinding("r", .8, "short", "b", "c")
	exact := NewEngineConfig()
	exact.QueryDedup = chaindedup.QueryConservative
	balanced := NewEngineConfig()
	balanced.QueryDedup = chaindedup.QueryBalanced
	for _, tc := range []struct {
		name   string
		config EngineConfig
		want   []*types.Finding
	}{
		{"default", NewEngineConfig(), []*types.Finding{long}},
		{"conservative", exact, []*types.Finding{long, short}},
		{"balanced", balanced, []*types.Finding{long}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scanner := New(Resources{}, nil, tc.config)
			got, err := scanner.selectFindings(t.Context(), []*types.Finding{long, short})
			require.NoError(t, err)
			require.ElementsMatch(t, tc.want, got)
		})
	}
	cfg := NewEngineConfig()
	cfg.QueryDedupSteps = []chaindedup.Step{}
	scanner := New(Resources{}, nil, cfg)
	require.NotNil(t, scanner.config.QueryDedupSteps)
	got, err := scanner.selectFindings(t.Context(), []*types.Finding{long, long, short})
	require.NoError(t, err)
	require.Equal(t, []*types.Finding{long, long, short}, got)
	cfg.QueryDedupSteps = []chaindedup.Step{chaindedup.StepCovered}
	scanner = New(Resources{}, nil, cfg)
	cfg.QueryDedupSteps[0] = chaindedup.StepSemantic
	require.Equal(t, []chaindedup.Step{chaindedup.StepCovered}, scanner.config.QueryDedupSteps)
	gap := nodeSequenceFinding("r", .8, "gap", "b", "c")
	gap.GraphGaps = []toolscontract.Gap{{Code: "unknown"}}
	got, err = scanner.selectFindings(t.Context(), []*types.Finding{long, gap})
	require.NoError(t, err)
	require.ElementsMatch(t, []*types.Finding{long, gap}, got)
	_, err = deduplicatePaths(t.Context(), []*types.Finding{long}, chaindedup.Options{Steps: []chaindedup.Step{"invalid"}}, nil)
	require.Error(t, err)
}

type planFacts struct {
	calls int
	err   error
}

// QueryChainFacts records conditional materialization and returns explicit function ownership.
func (f *planFacts) QueryChainFacts(_ context.Context, request toolscontract.ChainFactsRequest) (toolscontract.ChainFactsResult, error) {
	f.calls++
	if f.err != nil {
		return toolscontract.ChainFactsResult{}, f.err
	}
	chain, err := toolscontract.ChainFromPath(request.Path)
	if err != nil {
		return toolscontract.ChainFactsResult{}, err
	}
	for i := range chain.Nodes {
		chain.Nodes[i].Owner = chainfuncsflow.Function{ID: "body", Position: chainfuncsflow.Position{File: "main.go", Line: 1, Column: 1}}
	}
	return toolscontract.ChainFactsResult{Chain: chain}, nil
}

// TestQueryPlanFactsAreLazyAndFailuresPropagate protects the low-cost default and factual error boundary.
func TestQueryPlanFactsAreLazyAndFailuresPropagate(t *testing.T) {
	finding := nodeSequenceFinding("r", .8, "path", "a", "b")
	facts := &planFacts{}
	_, err := deduplicatePaths(t.Context(), []*types.Finding{finding}, chaindedup.Options{Scheme: chaindedup.QueryBalanced}, facts)
	require.NoError(t, err)
	require.Equal(t, 0, facts.calls)
	failure := errors.New("chain facts unavailable")
	facts.err = failure
	got, err := deduplicatePaths(t.Context(), []*types.Finding{finding}, chaindedup.Options{Scheme: chaindedup.QueryAggressive}, facts)
	require.ErrorIs(t, err, failure)
	require.Equal(t, []*types.Finding{finding}, got)
	require.Equal(t, 1, facts.calls)
}

// TestBalancedQueryKeepsDifferentCallOccurrences prevents coverage from undoing exact occurrence separation.
func TestBalancedQueryKeepsDifferentCallOccurrences(t *testing.T) {
	first := nodeSequenceFinding("r", .8, "first", "a", "b")
	second := nodeSequenceFinding("r", .8, "second", "a", "b")
	for _, f := range []*types.Finding{first, second} {
		f.Path[0].Edge.SourceFile = "main.go"
		f.Path[0].Edge.SourceCol = 2
	}
	first.Path[0].Edge.Line, second.Path[0].Edge.Line = 10, 11
	for _, scheme := range []chaindedup.QueryScheme{chaindedup.QueryConservative, chaindedup.QueryBalanced} {
		cfg := NewEngineConfig()
		cfg.QueryDedup = scheme
		scanner := New(Resources{}, nil, cfg)
		got, err := scanner.selectFindings(t.Context(), []*types.Finding{first, second})
		require.NoError(t, err)
		require.Equal(t, []*types.Finding{first, second}, got)
	}
}
