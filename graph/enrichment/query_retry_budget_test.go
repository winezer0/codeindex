package enrichment

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestDiscoveryBudgetProgression checks superseding discovery, hard bounds and real failures.
func TestDiscoveryBudgetProgression(t *testing.T) {
	failure := errors.New("read failed")
	for _, test := range []struct {
		name      string
		complete  bool
		readError bool
		wantNodes []int
	}{
		{name: "complete supersedes loss", complete: true, wantNodes: []int{256, 512}},
		{name: "hard bound retains loss", wantNodes: []int{256, 512, 1024}},
		{name: "read failure survives", readError: true, wantNodes: []int{256}},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := &retryTestProvider{}
			var nodes []int
			var retained toolscontract.QueryTruncation
			queries := 0
			err := RunFullValueFlowQuery(t.Context(), QueryCapabilities{BudgetedFullValue: provider}, FullValueFlowRetry{
				Budget: FullValueFlowBudget{Enabled: true, MaxTraversalNodes: 1024},
				Query:  func(context.Context) (bool, error) { queries++; return true, nil },
				Discover: func(_ context.Context, budget FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
					nodes = append(nodes, budget.MaxTraversalNodes)
					candidates := []FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "owner"}}
					if test.complete && budget.MaxTraversalNodes >= 512 {
						return candidates, nil
					}
					loss := &CandidateDiscoveryError{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxNodes}, ScannedNodes: budget.MaxTraversalNodes}}
					if test.readError {
						return candidates, errors.Join(loss, failure)
					}
					return candidates, loss
				},
				OnDiscoveryIncomplete: func(loss toolscontract.QueryTruncation) { retained = loss },
			})
			require.Equal(t, test.wantNodes, nodes)
			if test.readError {
				// A mixed discovery/read failure must never be converted into a budget retry.
				require.ErrorIs(t, err, failure)
				require.Zero(t, provider.upgrades)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 2, queries)
			require.Equal(t, 1, provider.upgrades)
			require.Equal(t, !test.complete, retained.Truncated)
			if !test.complete {
				require.Equal(t, 1024, retained.ScannedNodes)
			}
		})
	}
}

// TestDiscoveryBudgetBoundaries preserves semantic limits, cancellation and the pass cap.
func TestDiscoveryBudgetBoundaries(t *testing.T) {
	limit := NormalizeFullValueFlowBudget(FullValueFlowBudget{MaxTraversalNodes: 1_000_000})
	var nodes []int
	_, err := discoverWithinBudget(t.Context(), func(_ context.Context, budget FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
		nodes = append(nodes, budget.MaxTraversalNodes)
		return nil, &CandidateDiscoveryError{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxNodes}}}
	}, limit)
	require.Error(t, err)
	require.Equal(t, []int{256, 512, 1024, 1_000_000}, nodes)
	budget := NormalizeFullValueFlowBudget(FullValueFlowBudget{})
	require.Equal(t, budget, growDiscoveryBudget(budget, limit, []string{graphquery.TruncationMaxDepth}))
	upper := NormalizeFullValueFlowBudget(FullValueFlowBudget{MaxCandidates: 100, MaxTraversalNodes: 500, MaxTraversalEdges: 800, MaxFunctionFanout: 50})
	grown := growDiscoveryBudget(budget, upper, []string{graphquery.TruncationMaxCandidates, graphquery.TruncationMaxNodes, graphquery.TruncationMaxEdges, graphquery.TruncationMaxFanout})
	require.Equal(t, upper, grown)
	ctx, cancel := context.WithCancel(t.Context())
	_, err = discoverWithinBudget(ctx, func(context.Context, FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
		cancel()
		return nil, &CandidateDiscoveryError{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxNodes}}}
	}, limit)
	require.ErrorIs(t, err, context.Canceled)
}
