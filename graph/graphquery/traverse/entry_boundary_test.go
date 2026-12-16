package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestEntryBoundaryRetainsUnknownBranches prioritizes entry paths without declaring unrecognized sources unreachable.
func TestEntryBoundaryRetainsUnknownBranches(t *testing.T) {
	for _, limit := range []int{1, 8} {
		t.Run(string(rune('0'+limit)), func(t *testing.T) {
			graph := graph_memory.New()
			for _, pair := range [][2]string{{"upstream", "entry"}, {"entry", "middle"}, {"a-unknown", "sink"}, {"middle", "sink"}} {
				require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls}))
			}
			result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
				Policy: Policy{Profile: basetypes.FlowCall, BoundaryNodeIDs: []string{"entry"}, PreferBoundaryPaths: true,
					Budget: Budget{MaxPaths: limit, MaxDepth: 8}, Projection: querypolicy.ProjectionPersistedOnly}})
			require.NoError(t, err)
			paths := make(map[string]Path)
			for _, path := range result.Paths {
				paths[path.Nodes[0]] = path
				require.NotContains(t, path.Nodes, "upstream")
			}
			require.Equal(t, []string{"entry", "middle", "sink"}, paths["entry"].Nodes)
			if limit == 1 {
				require.Len(t, result.Paths, 1)
				require.True(t, result.Truncated)
				require.Contains(t, result.Truncation.Reasons, graphquery.TruncationPathBudget)
				return
			}
			require.Len(t, result.Paths, 2)
			require.Equal(t, []string{"a-unknown", "sink"}, paths["a-unknown"].Nodes)
			require.False(t, result.Truncated)
			require.Contains(t, result.Gaps, QueryGap{Nature: analysiscontract.DiagnosticMissing, Code: analysiscontract.GapEntrypointUnknown,
				Scope: analysiscontract.GapScopeRoot, From: "sink", BreakpointNodeID: "a-unknown", PrefixNodeIDs: []string{"sink", "a-unknown"}})
		})
	}
}

// TestEntryBoundaryAtDepthLimit avoids a false depth loss when the boundary is already reached.
func TestEntryBoundaryAtDepthLimit(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: "entry", To: "sink", Kind: basetypes.EdgeCalls}))
	result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{Profile: basetypes.FlowCall, BoundaryNodeIDs: []string{"entry"}, PreferBoundaryPaths: true,
			Budget: Budget{MaxPaths: 1, MaxDepth: 1}, Projection: querypolicy.ProjectionPersistedOnly}})
	require.NoError(t, err)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"entry", "sink"}, result.Paths[0].Nodes)
	require.False(t, result.Truncated)
	require.Empty(t, result.Gaps)
}

// TestEntryBoundaryCycleRetainsInvestigation captures recursive callers without manufacturing a registered entry.
func TestEntryBoundaryCycleRetainsInvestigation(t *testing.T) {
	graph := graph_memory.New()
	for _, pair := range [][2]string{{"a", "b"}, {"b", "a"}, {"a", "sink"}} {
		require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls}))
	}
	result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{Profile: basetypes.FlowCall, PreferBoundaryPaths: true, Budget: Budget{MaxPaths: 8, MaxDepth: 8}, Projection: querypolicy.ProjectionPersistedOnly}})
	require.NoError(t, err)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"b", "a", "sink"}, result.Paths[0].Nodes)
	require.False(t, result.Truncated)
	require.Len(t, result.Gaps, 2)
	require.Equal(t, analysiscontract.GapEntrypointUnknown, result.Gaps[0].Code)
	require.Equal(t, analysiscontract.GapEntrypointCycleBoundary, result.Gaps[1].Code)
}

// TestEntryBoundaryBudgetReasons keeps an unfinished source search distinct from a fully inspected leaf.
func TestEntryBoundaryBudgetReasons(t *testing.T) {
	graph := graph_memory.New()
	for _, pair := range [][2]string{{"entry", "middle"}, {"middle", "sink"}} {
		require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls}))
	}
	for _, budget := range []Budget{{MaxDepth: 1, MaxPaths: 8}, {MaxStates: 1, MaxPaths: 8}, {MaxEdges: 1, MaxPaths: 8}} {
		result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
			Policy: Policy{Profile: basetypes.FlowCall, PreferBoundaryPaths: true, Budget: budget, Projection: querypolicy.ProjectionPersistedOnly}})
		require.NoError(t, err)
		require.True(t, result.Truncated)
		require.Len(t, result.Paths, 1)
		unknown, bounded := false, false
		for _, gap := range result.Gaps {
			unknown = unknown || gap.Code == analysiscontract.GapEntrypointUnknown
			bounded = bounded || gap.Truncated && gap.BreakpointNodeID == "middle"
		}
		require.True(t, unknown)
		require.True(t, bounded)
	}
}
