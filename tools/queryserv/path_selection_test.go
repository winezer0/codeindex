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
	for _, scheme := range []chaindedup.QueryScheme{chaindedup.QueryExact, chaindedup.QueryEntries, chaindedup.QueryCovered, chaindedup.QueryFunctionFlow, chaindedup.QueryCompact, chaindedup.QueryNearbyLine} {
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
	for _, scheme := range []chaindedup.QueryScheme{chaindedup.QueryExact, chaindedup.QueryEntries, chaindedup.QueryCovered, chaindedup.QueryFunctionFlow, chaindedup.QueryCompact, chaindedup.QueryNearbyLine} {
		selected := original
		require.NoError(t, service.selectFlowPaths(t.Context(), &selected.FlowEvidence, scheme))
		require.NotEmpty(t, selected.PathSelection)
		selected.PathSelection = nil
		require.Equal(t, original, selected)
	}
}
