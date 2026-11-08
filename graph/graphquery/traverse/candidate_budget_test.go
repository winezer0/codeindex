package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateBudgetCompleteness distinguishes an omitted candidate set from a complete negative query.
func TestCandidateBudgetCompleteness(t *testing.T) {
	graph := graph_memory.New()
	nodes := []*basetypes.Node{
		{Name: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython},
		{Name: "first", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython},
		{Name: "second", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython},
	}
	for _, node := range nodes {
		node.InitNodeID()
	}
	supports := []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}
	edge := &basetypes.Edge{From: nodes[0].ID, To: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown"}).ToNodeID(),
		Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
		Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: nodes[1].ID, Supports: supports}, {CandidateID: nodes[2].ID, Supports: supports}}}}
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{edge}))
	engine, err := NewEngine(t.Context(), graph)
	require.NoError(t, err)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		t.Run(string(direction), func(t *testing.T) {
			request := QueryRequest{Starts: []string{nodes[0].ID}, Targets: []string{nodes[1].ID}, Direction: direction,
				Policy: Policy{Profile: basetypes.FlowCall, IncludePotentialCandidates: true, Budget: Budget{MaxCandidates: 1, MaxDepth: 8, MaxEdges: 64}}}
			if direction == querypolicy.DirectionReverse {
				request.Starts, request.Targets = request.Targets, request.Starts
			}
			result, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			if direction == querypolicy.DirectionForward {
				// Forward expansion must retain the incomplete candidate set because
				// either candidate could lead to the requested target.
				require.Empty(t, result.Paths)
				require.True(t, result.Truncated)
				require.Contains(t, result.Truncation.Reasons, graphquery.TruncationMaxCandidates)
			} else {
				// Reverse expansion is already scoped to the requested endpoint.
				require.Len(t, result.Paths, 1)
				require.False(t, result.Truncated)
			}
			request.Policy.Budget.MaxCandidates = 2
			complete, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			require.Len(t, complete.Paths, 1)
			require.False(t, complete.Truncated)
			relations, err := engine.QueryRelations(t.Context(), RelationQueryRequest{NodeID: request.Starts[0], Profile: basetypes.FlowCall,
				IncludePotentialCandidates: true, Reverse: direction == querypolicy.DirectionReverse, Budget: Budget{MaxCandidates: 1, MaxDepth: 8, MaxEdges: 64}})
			require.NoError(t, err)
			if direction == querypolicy.DirectionReverse {
				require.False(t, relations.Truncation.Truncated)
				require.NotContains(t, relations.Truncation.Reasons, graphquery.TruncationMaxCandidates)
			} else {
				require.True(t, relations.Truncation.Truncated)
				require.Contains(t, relations.Truncation.Reasons, graphquery.TruncationMaxCandidates)
			}
		})
	}
	require.NotContains(t, edge.Meta, basetypes.MetaQueryCandidateBranch)
}

// TestIncomingCandidateBudgetIgnoresUnrelatedTargets keeps fallback scans local to the requested frontier.
func TestIncomingCandidateBudgetIgnoresUnrelatedTargets(t *testing.T) {
	ctx, work := withQueryWorkStats(t.Context())
	unknown := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown"}).ToNodeID()
	supports := []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}
	edge := &basetypes.Edge{To: unknown, Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "first", Supports: supports}, {CandidateID: "second", Supports: supports}}}}
	require.Empty(t, collectIncomingCandidates(ctx, []*basetypes.Edge{edge}, map[string]struct{}{"unrelated": {}}, 1, Policy{IncludePotentialCandidates: true}))
	require.Zero(t, work.candidateLowerBound)
}

// TestIncomingCandidateBudgetCountsOnlyRequestedBranches keeps wide unresolved sets bounded to the active frontier.
func TestIncomingCandidateBudgetCountsOnlyRequestedBranches(t *testing.T) {
	ctx, work := withQueryWorkStats(t.Context())
	first := &basetypes.Edge{
		From: "caller", To: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown"}).ToNodeID(),
		Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
		Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
			{CandidateID: "requested", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}},
			{CandidateID: "unrequested-a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}},
			{CandidateID: "unrequested-b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}},
		}},
	}
	projection := collectIncomingCandidates(ctx, []*basetypes.Edge{first}, map[string]struct{}{"requested": {}}, 1, Policy{IncludePotentialCandidates: true})
	require.Len(t, projection["requested"], 1)
	require.Zero(t, work.candidateLowerBound)

	overflowContext, overflow := withQueryWorkStats(t.Context())
	projection = collectIncomingCandidates(overflowContext, []*basetypes.Edge{first}, map[string]struct{}{"requested": {}, "unrequested-a": {}}, 1, Policy{IncludePotentialCandidates: true})
	require.Empty(t, projection)
	require.Equal(t, 2, overflow.candidateLowerBound)
}
