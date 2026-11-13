package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidatePolicyFilteringKeepsAllEligibleAlternatives covers both traversal directions.
func TestCandidatePolicyFilteringKeepsAllEligibleAlternatives(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"a", "b", "c"} {
		require.NoError(t, graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}))
	}
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown"}).ToNodeID()
	edge := &basetypes.Edge{From: "a", To: unresolved, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
		Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
			{CandidateID: "b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
			{CandidateID: "c", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
		}}}
	require.NoError(t, graph.AddEdgeContext(ctx, edge))
	for _, direction := range []Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		t.Run(string(direction), func(t *testing.T) {
			request := QueryRequest{Starts: []string{"a"}, Targets: []string{"b", "c"}, Direction: direction,
				Policy: Policy{Profile: basetypes.FlowCall, IncludePotentialCandidates: true,
					Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTInferred}, States: []ResolutionState{querypolicy.StatePotential}},
					Budget:     Budget{MaxCandidates: 2, MaxPaths: 8, MaxDepth: 4}}}
			if direction == querypolicy.DirectionReverse {
				request.Starts, request.Targets = request.Targets, request.Starts
			}
			result := mustQueryContext(t, newEngine(graph), ctx, request)
			var paths [][]string
			for _, path := range result.Paths {
				paths = append(paths, path.Nodes)
				require.Equal(t, querypolicy.StatePotential, path.State)
			}
			require.ElementsMatch(t, [][]string{{"a", "b"}, {"a", "c"}}, paths)
			require.False(t, result.Truncated)
			// A genuine eligible overflow must remain visible, rather than choosing one target.
			request.Policy.Budget.MaxCandidates = 1
			result = mustQueryContext(t, newEngine(graph), ctx, request)
			require.True(t, result.Truncated)
			require.Empty(t, result.Paths)
		})
	}
	require.Equal(t, unresolved, edge.To)
	require.NotContains(t, edge.Meta, basetypes.MetaQueryCandidateBranch)
}

// TestCandidateProjectionGateChecksProjectedState prevents parent-state filtering regressions.
func TestCandidateProjectionGateChecksProjectedState(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	policy := Policy{IncludeDynamicCandidates: true,
		Confidence: ConfidenceFilter{States: []ResolutionState{querypolicy.StatePotential}}}
	require.True(t, candidateProjectionAllowed(policy, edge))
	require.False(t, candidateProjectionAllowed(policy, nil))
	policy.IncludeDynamicCandidates = false
	require.False(t, candidateProjectionAllowed(policy, edge))
	policy.IncludeDynamicCandidates = true
	policy.Confidence.States = []ResolutionState{querypolicy.StateResolved}
	require.False(t, candidateProjectionAllowed(policy, edge))
}
