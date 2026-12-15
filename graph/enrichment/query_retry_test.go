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
	statuses                     []FullValueFlowUpgradeStatus
	statusCandidates             []FullValueFlowCandidate
}

// FullValueFlowUpgradeStatus models revision-aware candidate selection without global snapshots.
func (p *retryTestProvider) FullValueFlowUpgradeStatus(candidates []FullValueFlowCandidate) []FullValueFlowUpgradeStatus {
	p.statusCandidates = candidates
	var selected []FullValueFlowUpgradeStatus
	for _, status := range p.statuses {
		for _, candidate := range candidates {
			if status.CandidateKey == CandidateIdentity(candidate) && status.Revision == candidate.Revision {
				selected = append(selected, status)
				break
			}
		}
	}
	return selected
}

// TestRetryStatusesAreRequestScoped rejects other candidates, revisions and budgets.
func TestRetryStatusesAreRequestScoped(t *testing.T) {
	candidate := FullValueFlowCandidate{FilePath: "a.go", FunctionID: "handler", Revision: "current"}
	budget := DefaultFullValueFlowBudget()
	budget.Enabled = true
	want := FullValueFlowUpgradeStatus{CandidateKey: CandidateIdentity(candidate), Revision: candidate.Revision, Budget: budget, State: FullValueFlowUpgradeStateUpgraded}
	otherCandidate, otherRevision, otherBudget := want, want, want
	otherCandidate.CandidateKey = CandidateIdentity(FullValueFlowCandidate{FilePath: "other.go", FunctionID: "other"})
	otherRevision.Revision = "old"
	otherBudget.Budget.MaxCandidates++
	for _, eligible := range []bool{true, false} {
		t.Run(map[bool]string{true: "attempted", false: "not_attempted"}[eligible], func(t *testing.T) {
			provider := &retryTestProvider{candidates: []FullValueFlowCandidate{candidate}, statuses: []FullValueFlowUpgradeStatus{otherCandidate, otherRevision, otherBudget, want}}
			var got []FullValueFlowUpgradeStatus
			err := RunFullValueFlowQuery(t.Context(), QueryCapabilities{BudgetedFullValue: provider, CandidateResolver: provider, UpgradeStatus: provider}, FullValueFlowRetry{
				Budget:            budget,
				Query:             func(context.Context) (bool, error) { return eligible, nil },
				OnUpgradeStatuses: func(statuses []FullValueFlowUpgradeStatus) { got = statuses },
			})
			require.NoError(t, err)
			if eligible {
				require.Equal(t, NormalizeFullValueFlowCandidates([]FullValueFlowCandidate{candidate}), provider.statusCandidates)
				require.Equal(t, []FullValueFlowUpgradeStatus{want}, got)
			} else {
				require.Nil(t, provider.statusCandidates)
				require.Nil(t, got)
			}
		})
	}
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
				Budget:                FullValueFlowBudget{Enabled: true, MaxCandidates: 1, MaxTraversalNodes: 7},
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

// TestFullValueFlowRetryOptIn preserves base evidence and errors without discovery when disabled.
func TestFullValueFlowRetryOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "default_disabled", true: "explicit_enabled"}[enabled], func(t *testing.T) {
			provider := &retryTestProvider{candidates: []FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "f"}}}
			base := toolscontract.FlowPathResult{FlowEvidence: toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{{Code: "no_path"}}}}
			var result toolscontract.FlowPathResult
			queries := 0
			err := RunFullValueFlowQuery(t.Context(), QueryCapabilities{BudgetedFullValue: provider, CandidateResolver: provider}, FullValueFlowRetry{
				Budget: FullValueFlowBudget{Enabled: enabled},
				Query:  func(context.Context) (bool, error) { queries++; result = base; return true, nil },
			})
			require.NoError(t, err)
			require.Equal(t, base, result)
			if enabled {
				require.Equal(t, 2, queries)
				require.Equal(t, 1, provider.upgrades)
				require.Equal(t, 1, provider.discoveries)
			} else {
				require.Equal(t, 1, queries)
				require.Zero(t, provider.upgrades)
				require.Zero(t, provider.discoveries)
			}
		})
	}
}
