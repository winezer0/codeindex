package enrichment

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

type retryTestProvider struct {
	candidates                   []FullValueFlowCandidate
	discoveryError, upgradeError error
	discoveries, upgrades        int
	budget                       FullValueFlowBudget
}

// ResolveFullValueFlowCandidates records bounded discovery without a graph dependency.
func (p *retryTestProvider) ResolveFullValueFlowCandidates(_ context.Context, _ []string, budget FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
	p.discoveries++
	p.budget = budget
	return p.candidates, p.discoveryError
}

// UpgradeFullValueFlowWithBudget records the exact expansion limits and normalized candidates.
func (p *retryTestProvider) UpgradeFullValueFlowWithBudget(_ context.Context, candidates []FullValueFlowCandidate, budget FullValueFlowBudget) error {
	p.upgrades++
	p.candidates, p.budget = candidates, budget
	return p.upgradeError
}

// TestFullValueFlowRetryLifecycle checks one retry, errors, unsupported capabilities and shared budgets.
func TestFullValueFlowRetryLifecycle(t *testing.T) {
	failure := errors.New("backend failed")
	for _, test := range []struct {
		name                                    string
		eligible                                bool
		queryError, discoverError, upgradeError error
		queries, discoveries, upgrades          int
		wantError                               error
	}{
		{"retry", true, nil, nil, nil, 2, 1, 1, nil},
		{"complete", false, nil, nil, nil, 1, 0, 0, nil},
		{"query fails", true, failure, nil, nil, 1, 0, 0, failure},
		{"discovery fails", true, nil, failure, nil, 1, 1, 0, failure},
		{"upgrade fails", true, nil, nil, failure, 1, 1, 1, failure},
		{"discovery unsupported", true, nil, toolscontract.ErrCapabilityUnavailable, nil, 1, 1, 0, nil},
		{"upgrade unsupported", true, nil, nil, toolscontract.ErrCapabilityUnavailable, 2, 1, 1, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := &retryTestProvider{candidates: []FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "f", Capability: "field_binding"}, {FilePath: "a.go", FunctionID: "f", Capability: "field_binding"}, {FilePath: "a.go", FunctionID: "f", Capability: "memory_binding"}}, discoveryError: test.discoverError, upgradeError: test.upgradeError}
			queries := 0
			err := RunFullValueFlowQuery(t.Context(), QueryCapabilities{BudgetedFullValue: provider, CandidateResolver: provider}, FullValueFlowRetry{
				OnDiscoveryIncomplete: func(value toolscontract.QueryTruncation) { require.True(t, value.Truncated) },
				Budget:                FullValueFlowBudget{MaxCandidates: 1, MaxTraversalNodes: 7},
				Query:                 func(context.Context) (bool, error) { queries++; return test.eligible, test.queryError },
			})
			require.ErrorIs(t, err, test.wantError)
			require.Equal(t, test.queries, queries)
			require.Equal(t, test.discoveries, provider.discoveries)
			require.Equal(t, test.upgrades, provider.upgrades)
			if provider.upgrades > 0 {
				require.Len(t, provider.candidates, 1)
				require.Equal(t, 7, provider.budget.MaxTraversalNodes)
				require.Positive(t, provider.budget.MaxValueFlowEdges)
			}
		})
	}
}

// TestFullValueFlowRetryBoundaries checks cancellation and unavailable optional ports.
func TestFullValueFlowRetryBoundaries(t *testing.T) {
	require.ErrorIs(t, RunFullValueFlowQuery(nil, QueryCapabilities{}, FullValueFlowRetry{}), toolscontract.ErrCapabilityUnavailable)
	require.ErrorIs(t, RunFullValueFlowQuery(t.Context(), QueryCapabilities{}, FullValueFlowRetry{}), toolscontract.ErrCapabilityUnavailable)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, RunFullValueFlowQuery(ctx, QueryCapabilities{}, FullValueFlowRetry{Query: func(context.Context) (bool, error) { t.Fatal("query after cancel"); return false, nil }}), context.Canceled)
	queries := 0
	require.NoError(t, RunFullValueFlowQuery(t.Context(), QueryCapabilities{}, FullValueFlowRetry{Query: func(context.Context) (bool, error) { queries++; return true, nil }}))
	require.Equal(t, 1, queries)
	provider := &retryTestProvider{}
	require.NoError(t, RunFullValueFlowQuery(t.Context(), QueryCapabilities{BudgetedFullValue: provider, CandidateResolver: provider}, FullValueFlowRetry{Query: func(context.Context) (bool, error) { return true, nil }}))
	require.Zero(t, provider.upgrades)
}
