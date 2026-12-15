package flowhttp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type upgradeQueryStub struct {
	pairs         []toolscontract.FlowPathRequest
	neighborhoods []toolscontract.FlowNeighborhoodRequest
	upgrades      int
	readActive    bool
	Err           error
	result        toolscontract.FlowNeighborhoodResult
}

// TestCallQueriesDoNotTriggerValueFlow rejects unrelated enrichment in either direction.
func TestCallQueriesDoNotTriggerValueFlow(t *testing.T) {
	for _, direction := range []toolscontract.FlowDirection{toolscontract.FlowDirectionForward, toolscontract.FlowDirectionReverse} {
		t.Run(string(direction), func(t *testing.T) {
			q := &upgradeQueryStub{}
			observed := false
			resources := q.resources()
			resources.onUpgradeStatuses = func([]enrichment.FullValueFlowUpgradeStatus) { observed = true }
			request := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"os/exec.Command"}, Direction: direction,
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 24}}
			_, err := runNativeNeighborhoodFlow(t.Context(), resources, request)
			require.NoError(t, err)
			require.Equal(t, []toolscontract.FlowNeighborhoodRequest{request}, q.neighborhoods)
			require.Zero(t, q.upgrades)
			require.False(t, observed)
			_, err = runNativePairFlow(t.Context(), resources, toolscontract.FlowPathRequest{FlowQueryOptions: request.FlowQueryOptions})
			require.NoError(t, err)
			require.Len(t, q.pairs, 1)
			require.Zero(t, q.upgrades)
		})
	}
}

// QueryPaths records the complete pair request for retry comparisons.
func (q *upgradeQueryStub) QueryFlowPaths(_ context.Context, request toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	q.pairs = append(q.pairs, request)
	return toolscontract.FlowPathResult{}, nil
}

// QueryNeighborhood records the complete one-sided request for retry comparisons.
func (q *upgradeQueryStub) QueryFlowNeighborhood(_ context.Context, request toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	q.neighborhoods = append(q.neighborhoods, request)
	return q.result, nil
}

// TestCallQueryPreservesNativeDiagnostics keeps genuine traversal loss visible without enrichment.
func TestCallQueryPreservesNativeDiagnostics(t *testing.T) {
	q := &upgradeQueryStub{result: toolscontract.FlowNeighborhoodResult{
		FlowEvidence: toolscontract.FlowEvidence{Truncated: true, TruncationReasons: []string{graphquery.TruncationMaxDepth},
			Gaps: []toolscontract.Gap{{ID: graphquery.GapCallerMissing, Code: graphquery.GapCallerMissing}}},
		Roots: []toolscontract.FlowRootResult{{State: toolscontract.FlowRootIncomplete}},
	}}
	result, err := runNativeNeighborhoodFlow(t.Context(), q.resources(), toolscontract.FlowNeighborhoodRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall},
	})
	require.NoError(t, err)
	require.Equal(t, q.result, result)
	require.Zero(t, q.upgrades)
}

// ResolveFullValueFlowCandidates supplies a deterministic coordinator-contract candidate.
func (q *upgradeQueryStub) ResolveFullValueFlowCandidates(context.Context, []string, enrichment.FullValueFlowBudget) ([]enrichment.FullValueFlowCandidate, error) {
	return []enrichment.FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "caller"}}, nil
}

// UpgradeFullValueFlowWithBudget records expansion attempts and preserves producer errors.
func (q *upgradeQueryStub) UpgradeFullValueFlowWithBudget(context.Context, []enrichment.FullValueFlowCandidate, enrichment.FullValueFlowBudget) error {
	if q.readActive {
		return errors.New("upgrade attempted inside a borrowed read lease")
	}
	q.upgrades++
	return q.Err
}

// TestFlowUpgradePreservesRequests prevents retries from losing slots, scope, budgets or revisions.
func TestFlowUpgradePreservesRequests(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		q := &upgradeQueryStub{}
		pair := toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink"},
			FlowQueryOptions: toolscontract.FlowQueryOptions{SourceReturnIndexes: map[string][]int{"source": {0}}, TargetArgIndexes: map[string][]int{"sink": {2}},
				Profile: basetypes.FlowTaint, MaxDepth: 3, ScanBudget: 17, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope", Packages: []string{"package"}}}
		one := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"source"}, Direction: toolscontract.FlowDirectionReverse, FlowQueryOptions: pair.FlowQueryOptions}
		if pinned {
			pair.ExpectedRevision, one.ExpectedRevision = "frozen", "frozen"
		}
		_, err := runNativePairFlow(t.Context(), q.resources(), pair)
		require.NoError(t, err)
		_, err = runNativeNeighborhoodFlow(t.Context(), q.resources(), one)
		require.NoError(t, err)
		wantQueries, wantUpgrades := 2, 2
		if pinned {
			wantQueries, wantUpgrades = 1, 0
		}
		require.Len(t, q.pairs, wantQueries)
		require.Len(t, q.neighborhoods, wantQueries)
		require.Equal(t, wantUpgrades, q.upgrades)
		for _, request := range q.pairs {
			require.Equal(t, pair, request)
		}
		for _, request := range q.neighborhoods {
			require.Equal(t, one, request)
		}
	}
}

// TestFlowUpgradeFailureRemainsAnError prevents failed expansion from becoming a safe verdict.
func TestFlowUpgradeFailureRemainsAnError(t *testing.T) {
	failure := errors.New("producer failed")
	q := &upgradeQueryStub{Err: failure}
	_, err := runNativePairFlow(t.Context(), q.resources(), toolscontract.FlowPathRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint}})
	require.ErrorIs(t, err, failure)
	require.Len(t, q.pairs, 1)
	_, err = runNativeNeighborhoodFlow(t.Context(), q.resources(), toolscontract.FlowNeighborhoodRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint}})
	require.ErrorIs(t, err, failure)
	require.Len(t, q.neighborhoods, 1)
}

func (q *upgradeQueryStub) resources() nativeFlowResources {
	return nativeFlowResources{
		budget: enrichment.FullValueFlowBudget{Enabled: true},
		read: func(ctx context.Context, fn func(nativeFlowReader) error) error {
			q.readActive = true
			defer func() { q.readActive = false }()
			return fn(q)
		},
		capabilities: enrichment.QueryCapabilities{BudgetedFullValue: q, CandidateResolver: q},
	}
}

func TestFlowUpgradePreservesPinnedSnapshot(t *testing.T) {
	q := &upgradeQueryStub{}
	options := toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, ExpectedSnapshotIdentity: "base:overlay"}
	pair := toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink"}, FlowQueryOptions: options}
	one := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"source"}, Direction: toolscontract.FlowDirectionReverse, FlowQueryOptions: options}
	_, err := runNativePairFlow(t.Context(), q.resources(), pair)
	require.NoError(t, err)
	_, err = runNativeNeighborhoodFlow(t.Context(), q.resources(), one)
	require.NoError(t, err)
	require.Equal(t, []toolscontract.FlowPathRequest{pair}, q.pairs)
	require.Equal(t, []toolscontract.FlowNeighborhoodRequest{one}, q.neighborhoods)
	require.Zero(t, q.upgrades)
}
