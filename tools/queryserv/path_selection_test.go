package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestFlowSelectionPreservesEvidenceAndOutcomes checks the public cached pair and root contracts.
func TestFlowSelectionPreservesEvidenceAndOutcomes(t *testing.T) {
	service := newNeighborhoodService(t)
	for _, scheme := range []chaindedup.QueryScheme{chaindedup.QueryExact, chaindedup.QueryEntries, chaindedup.QueryCovered, chaindedup.QueryFunctionFlow, chaindedup.QueryNearbyLine} {
		t.Run(string(scheme), func(t *testing.T) {
			options := toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 1024, MaxNodeOccurrences: 2, Limit: 8}
			request := toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink", "missing"}, FlowQueryOptions: options}
			baseline, err := service.QueryFlowPaths(t.Context(), request)
			require.NoError(t, err)
			request.ResultDedup = scheme
			selected, err := service.QueryFlowPaths(t.Context(), request)
			require.NoError(t, err)
			require.Equal(t, []toolscontract.SelectedFlowPath{{PathID: baseline.Paths[0].ID}}, selected.PathSelection)
			selected.PathSelection = nil
			selected.EffectiveOptions.ResultDedup = ""
			require.Equal(t, baseline, selected)
			n := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"source", "missing"}, Direction: toolscontract.FlowDirectionForward, FlowQueryOptions: options}
			roots, err := service.QueryFlowNeighborhood(t.Context(), n)
			require.NoError(t, err)
			n.ResultDedup = scheme
			view, err := service.QueryFlowNeighborhood(t.Context(), n)
			require.NoError(t, err)
			require.Equal(t, []toolscontract.SelectedFlowPath{{PathID: roots.Paths[0].ID}}, view.PathSelection)
			view.PathSelection = nil
			view.EffectiveOptions.ResultDedup = ""
			require.Equal(t, roots, view)
			// Repeat through the cache and mutate the view to verify detached results.
			cached, err := service.QueryFlowNeighborhood(t.Context(), n)
			require.NoError(t, err)
			cached.PathSelection[0].PathID = "changed"
			again, err := service.QueryFlowNeighborhood(t.Context(), n)
			require.NoError(t, err)
			require.Equal(t, roots.Paths[0].ID, again.PathSelection[0].PathID)
		})
	}
	_, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{ResultDedup: "unknown"}})
	require.Error(t, err)
}

// TestSelectionDoesNotRewriteStatistics checks one immutable result independent of cache warmth.
func TestSelectionDoesNotRewriteStatistics(t *testing.T) {
	service := newNeighborhoodService(t)
	original, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink", "missing"}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxNodeOccurrences: 2}})
	require.NoError(t, err)
	original.Truncated = true
	original.TruncationReason = "budget-test"
	original.TruncationReasons = []string{"budget-test"}
	for _, scheme := range []chaindedup.QueryScheme{chaindedup.QueryExact, chaindedup.QueryEntries, chaindedup.QueryCovered, chaindedup.QueryFunctionFlow, chaindedup.QueryNearbyLine} {
		selected := original
		require.NoError(t, service.selectFlowPaths(t.Context(), &selected.FlowEvidence, chaindedup.Options{Scheme: scheme}))
		require.NotEmpty(t, selected.PathSelection)
		selected.PathSelection = nil
		require.Equal(t, original, selected)
	}
}

// TestOrderedSelectionTransport preserves order, empty plans and the full immutable evidence.
func TestOrderedSelectionTransport(t *testing.T) {
	service := newNeighborhoodService(t)
	options := toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 1024, MaxNodeOccurrences: 2, Limit: 8}
	request := toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink", "missing"}, FlowQueryOptions: options}
	baseline, err := service.QueryFlowPaths(t.Context(), request)
	require.NoError(t, err)
	for _, steps := range [][]chaindedup.Step{{}, {chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepCovered},
		{chaindedup.StepNearbyLine, chaindedup.StepExact}, {chaindedup.StepFunctionFlow}} {
		request.ResultDedupSteps = steps
		got, err := service.QueryFlowPaths(t.Context(), request)
		require.NoError(t, err)
		require.Equal(t, steps, got.EffectiveOptions.ResultDedupSteps)
		require.Equal(t, []toolscontract.SelectedFlowPath{{PathID: baseline.Paths[0].ID}}, got.PathSelection)
		got.EffectiveOptions.ResultDedupSteps, got.PathSelection = nil, nil
		require.Equal(t, baseline, got)
		cached, err := service.QueryFlowPaths(t.Context(), request)
		require.NoError(t, err)
		require.Equal(t, steps, cached.EffectiveOptions.ResultDedupSteps)
	}
	request.ResultDedup = chaindedup.QueryExact
	_, err = service.QueryFlowPaths(t.Context(), request)
	require.Error(t, err)
	request.ResultDedup = ""
	request.ResultDedupSteps = []chaindedup.Step{"unknown"}
	_, err = service.QueryFlowPaths(t.Context(), request)
	require.Error(t, err)
	_, err = service.QueryFlowNeighborhood(t.Context(), toolscontract.FlowNeighborhoodRequest{FlowQueryOptions: request.FlowQueryOptions})
	require.Error(t, err)
	first, err := queryCacheKey("flow", toolscontract.FlowQueryOptions{})
	require.NoError(t, err)
	empty, err := queryCacheKey("flow", toolscontract.FlowQueryOptions{ResultDedupSteps: []chaindedup.Step{}})
	require.NoError(t, err)
	a, err := queryCacheKey("flow", toolscontract.FlowQueryOptions{ResultDedupSteps: []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact}})
	require.NoError(t, err)
	b, err := queryCacheKey("flow", toolscontract.FlowQueryOptions{ResultDedupSteps: []chaindedup.Step{chaindedup.StepExact, chaindedup.StepEntries}})
	require.NoError(t, err)
	require.NotEqual(t, first, empty)
	require.NotEqual(t, a, b)
}

// TestSelectionComparesFlowsInsteadOfLabels retains original classifications while reconciling identical flows.
func TestSelectionComparesFlowsInsteadOfLabels(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*toolscontract.GraphPath)
		want   []toolscontract.SelectedFlowPath
	}{
		{"classification", func(*toolscontract.GraphPath) {}, []toolscontract.SelectedFlowPath{{PathID: "primary"}}},
		{"relation", func(p *toolscontract.GraphPath) { p.Edges[0].Kind = basetypes.EdgeValueFlow }, []toolscontract.SelectedFlowPath{{PathID: "alternate"}, {PathID: "primary"}}},
		{"position", func(p *toolscontract.GraphPath) { p.Edges[0].SourceCol++ }, []toolscontract.SelectedFlowPath{{PathID: "alternate"}, {PathID: "primary"}}},
		{"incomplete", func(p *toolscontract.GraphPath) { p.Truncated = true }, []toolscontract.SelectedFlowPath{{PathID: "alternate"}, {PathID: "primary"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			primary := toolscontract.GraphPath{ID: "primary", Classification: toolscontract.FlowPathExecutionOnly,
				Confidence: .9, NodeIDs: []string{"source", "sink"}, Edges: []toolscontract.EdgeInfo{
					{From: "source", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10, SourceCol: 3},
				}}
			alternate := toolscontract.CloneGraphPath(primary)
			alternate.ID, alternate.Classification, alternate.Confidence = "alternate", toolscontract.FlowPathVerified, .4
			test.change(&alternate)
			evidence := toolscontract.FlowEvidence{SnapshotIdentity: "snapshot", Paths: []toolscontract.GraphPath{primary, alternate}}
			before := toolscontract.CloneGraphPath(primary)
			require.NoError(t, (&Service{}).selectFlowPaths(t.Context(), &evidence, chaindedup.Options{Scheme: chaindedup.QueryExact}))
			require.Equal(t, test.want, evidence.PathSelection)
			require.Equal(t, before, evidence.Paths[0])
			require.Equal(t, alternate, evidence.Paths[1])
			require.Equal(t, toolscontract.FlowPathExecutionOnly, evidence.Paths[0].Classification)
		})
	}
}
