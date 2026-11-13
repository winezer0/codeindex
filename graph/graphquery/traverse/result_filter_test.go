package traverse

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestUniqueEdgesPreservesQueryBindings reproduces evidence lost before traversal.
func TestUniqueEdgesPreservesQueryBindings(t *testing.T) {
	base := basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeArgOf,
		SourceFile: "call.go", Line: 12, Origin: basetypes.OriginASTResolved}
	for _, tt := range []struct {
		name string
		edit func(*basetypes.Edge)
	}{
		{"column", func(e *basetypes.Edge) { e.SourceCol = 8 }},
		{"argument", func(e *basetypes.Edge) { e.Meta = map[string]any{basetypes.MetaArgIndex: 2} }},
		{"return", func(e *basetypes.Edge) { e.Meta = map[string]any{basetypes.MetaReturnPosition: 1} }},
		{"callsite", func(e *basetypes.Edge) { e.Meta = map[string]any{basetypes.MetaCallSiteID: "other"} }},
		{"potential", func(e *basetypes.Edge) { e.Meta = map[string]any{basetypes.MetaQueryCandidateBranch: true} }},
		{"projection_binding", func(e *basetypes.Edge) {
			e.Kind = basetypes.EdgeRouteToHandler
			e.Meta = map[string]any{basetypes.MetaArgIndex: 2}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			first, second := base, base
			tt.edit(&second)
			first.Kind = second.Kind
			for _, input := range [][]*basetypes.Edge{{&first, &second}, {&second, &first}} {
				got, err := uniqueEdges(input)
				require.NoError(t, err)
				require.ElementsMatch(t, []*basetypes.Edge{&first, &second}, got)
			}
		})
	}
}

// TestFilteredCandidateDoesNotConsumeBudget isolates policy filtering from expansion limits.
func TestFilteredCandidateDoesNotConsumeBudget(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, byKind := range []bool{false, true} {
			t.Run(fmt.Sprintf("reverse_%t_kind_%t", reverse, byKind), func(t *testing.T) {
				ctx, work := withQueryWorkStats(context.Background())
				edge := &basetypes.Edge{From: "a", To: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown"}).ToNodeID(),
					Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
					Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
						{CandidateID: "b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
						{CandidateID: "c", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
					}}}
				require.True(t, basetypes.IsUnresolvedTarget(edge.To))
				require.Equal(t, []string{"b", "c"}, CandidateNodeIDsFromEdge(edge))
				policy := Policy{IncludePotentialCandidates: true, Budget: Budget{MaxCandidates: 1},
					Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}}
				if byKind {
					policy.Confidence.Origins = nil
					policy.AllowedKinds = []basetypes.EdgeKind{basetypes.EdgeReads}
				}
				if reverse {
					got := collectIncomingCandidates(ctx, []*basetypes.Edge{edge}, stringSet([]string{"b", "c"}), 1, policy)
					require.Empty(t, got)
				} else {
					_, err := expandPotentialEdgesBatch(ctx, graph_memory.New(), map[string][]*basetypes.Edge{"a": {edge}}, policy)
					require.NoError(t, err)
				}
				require.Zero(t, work.candidateLowerBound, "excluded edges cannot truncate an eligible query")
			})
		}
	}
}

// TestCallCoverageBeforeBudgets ensures repeated positions cannot hide a distinct branch.
func TestCallCoverageBeforeBudgets(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"a", "b", "c", "d"} {
		require.NoError(t, graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}))
	}
	for line := 1; line <= 8; line++ {
		require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls,
			Line: line, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaCallSiteID: fmt.Sprint(line)}}))
	}
	for _, pair := range [][2]string{{"b", "c"}, {"a", "c"}, {"c", "d"}} {
		require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: pair[0], To: pair[1],
			Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}))
	}
	result := mustQueryContext(t, newEngine(graph), ctx, QueryRequest{Starts: []string{"a"}, Targets: []string{"d"},
		Policy: Policy{Profile: basetypes.FlowCall, ReturnMode: querypolicy.ReturnTopPaths,
			Budget: Budget{MaxPaths: 4, MaxFanout: 2, MaxDepth: 8, MaxEdges: 20, MaxStates: 20}}})
	var paths [][]string
	for _, path := range result.Paths {
		paths = append(paths, path.Nodes)
	}
	require.ElementsMatch(t, [][]string{{"a", "b", "c", "d"}, {"a", "c", "d"}}, paths)
	require.False(t, result.Truncated)
	raw, err := graph.GetOutEdgesContext(ctx, "a")
	require.NoError(t, err)
	require.Len(t, raw, 9, "query convergence must not change persisted facts")
}

// TestMergePathsRetainsBindingAlternatives reproduces node-only path identity collisions.
func TestMergePathsRetainsBindingAlternatives(t *testing.T) {
	first := Path{Nodes: []string{"a", "b"}, Edges: []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeArgOf,
		Meta: map[string]any{basetypes.MetaArgIndex: 1}}}}
	second := first
	second.Edges = []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeArgOf,
		Meta: map[string]any{basetypes.MetaArgIndex: 2}}}
	result := mergePathResults(QueryResult{Paths: []Path{first}}, QueryResult{Paths: []Path{second}}, Policy{Budget: Budget{MaxPaths: 2}})
	require.Equal(t, []Path{first, second}, result.Paths)
	require.False(t, result.Truncated)
	duplicate := mergePathResults(result, QueryResult{Paths: []Path{first, second}}, Policy{Budget: Budget{MaxPaths: 2}})
	require.Equal(t, result.Paths, duplicate.Paths)
	require.False(t, duplicate.Truncated, "duplicates cannot exhaust the path budget")
}

// TestCallConvergenceBoundaries preserves independent query semantics and raw inputs.
func TestCallConvergenceBoundaries(t *testing.T) {
	base := basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved,
		Line: 1, Meta: map[string]any{basetypes.MetaCallSiteID: "one"}}
	for _, tt := range []struct {
		name    string
		profile basetypes.FlowProfile
		edit    func(*basetypes.Edge)
		merge   bool
	}{
		{"positions", basetypes.FlowCall, func(e *basetypes.Edge) {
			e.Line, e.SourceCol, e.SourceFile = 10, 6, "other.go"
			e.Meta = map[string]any{basetypes.MetaCallSiteID: "two", basetypes.MetaOccurrenceID: "occ", basetypes.MetaOccurrenceOrdinal: 2}
		}, true},
		{"taint", basetypes.FlowTaint, func(e *basetypes.Edge) { e.Line = 10 }, false},
		{"origin", basetypes.FlowCall, func(e *basetypes.Edge) { e.Origin = basetypes.OriginASTInferred }, false},
		{"candidate", basetypes.FlowCall, func(e *basetypes.Edge) {
			e.Meta = map[string]any{basetypes.MetaQueryCandidateBranch: true}
		}, false},
		{"slot", basetypes.FlowCall, func(e *basetypes.Edge) {
			e.Meta = map[string]any{basetypes.MetaArgIndex: 2}
		}, false},
		{"receiver", basetypes.FlowCall, func(e *basetypes.Edge) {
			e.Meta = map[string]any{basetypes.MetaCallReceiverMode: "instance"}
		}, false},
		{"noncall", basetypes.FlowCall, func(e *basetypes.Edge) { e.Kind = basetypes.EdgeWrites }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := base
			tt.edit(&other)
			input := []*basetypes.Edge{&base, &other}
			got, err := convergeCallEdges(input, Policy{Profile: tt.profile})
			require.NoError(t, err)
			want := input
			if tt.merge {
				want = input[:1]
			}
			require.Equal(t, want, got)
			require.Equal(t, "one", base.Meta[basetypes.MetaCallSiteID])
			require.Equal(t, 1, base.Line)
		})
	}
	got, err := convergeCallEdges(nil, Policy{Profile: basetypes.FlowCall})
	require.NoError(t, err)
	require.Empty(t, got)
	malformed := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Meta: map[string]any{"bad": make(chan int)}}
	other := *malformed
	_, err = uniqueEdges([]*basetypes.Edge{nil, {}, malformed, &other})
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	_, err = convergeCallEdges([]*basetypes.Edge{nil, malformed, &other}, Policy{Profile: basetypes.FlowCall})
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
}
