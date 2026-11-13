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

// TestDiagnosticVariantsDoNotHideCallBranches checks convergence before bounded traversal.
func TestDiagnosticVariantsDoNotHideCallBranches(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"a", "b", "c", "d"} {
		require.NoError(t, graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}))
	}
	var inputs []*basetypes.Edge
	for line := 1; line <= 8; line++ {
		edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Line: line,
			Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaResolverReason: fmt.Sprintf("explanation %d", line)}}
		inputs = append(inputs, edge)
		require.NoError(t, graph.AddEdgeContext(ctx, edge))
	}
	for _, pair := range [][2]string{{"b", "c"}, {"a", "c"}, {"c", "d"}} {
		require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}))
	}
	engine := newEngine(graph)
	for _, direction := range []Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		t.Run(string(direction), func(t *testing.T) {
			request := QueryRequest{Starts: []string{"a"}, Targets: []string{"d"}, Direction: direction,
				Policy: Policy{Profile: basetypes.FlowCall, ReturnMode: querypolicy.ReturnTopPaths,
					Budget: Budget{MaxPaths: 4, MaxFanout: 2, MaxDepth: 8, MaxEdges: 20, MaxStates: 20}}}
			if direction == querypolicy.DirectionReverse {
				request.Starts, request.Targets = request.Targets, request.Starts
			}
			result := mustQueryContext(t, engine, ctx, request)
			var paths [][]string
			for _, path := range result.Paths {
				paths = append(paths, path.Nodes)
				if len(path.Nodes) == 4 {
					require.Len(t, path.Edges[0].Meta[edgeidentity.MetaResolverReasons], 8)
				}
			}
			require.ElementsMatch(t, [][]string{{"a", "b", "c", "d"}, {"a", "c", "d"}}, paths)
			require.False(t, result.Truncated)
		})
	}
	for _, edge := range inputs {
		require.NotContains(t, edge.Meta, edgeidentity.MetaResolverReasons)
	}
	raw, err := engine.OutgoingEdgesContext(ctx, "a", Policy{Profile: basetypes.FlowCall})
	require.NoError(t, err)
	require.Len(t, raw, 9)
}

// TestIdentityErrorsAndQueryCacheLifetime rejects unstable identities and stale pointer reuse.
func TestIdentityErrorsAndQueryCacheLifetime(t *testing.T) {
	left, err := pathKey(Path{Nodes: []string{"a\x00b", "c"}})
	require.NoError(t, err)
	right, err := pathKey(Path{Nodes: []string{"a", "b\x00c"}})
	require.NoError(t, err)
	require.NotEqual(t, left, right)
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Meta: map[string]any{basetypes.MetaFieldPath: "first"}}
	cache := newEdgeIdentityCache()
	first, err := cache.key(edge, false)
	require.NoError(t, err)
	repeat, err := cache.key(edge, false)
	require.NoError(t, err)
	require.Equal(t, first, repeat)
	require.Len(t, cache.evidence, 1)
	edge.Meta[basetypes.MetaFieldPath] = "second"
	second, err := newEdgeIdentityCache().key(edge, false)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	edge.Meta["invalid"] = make(chan int)
	_, err = newEdgeIdentityCache().key(edge, false)
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	path := Path{Nodes: []string{"a", "b"}, Edges: []*basetypes.Edge{edge}}
	_, err = pathKey(path)
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	result := mergePathResults(QueryResult{Paths: []Path{path}}, QueryResult{}, Policy{Budget: Budget{MaxPaths: 2}})
	require.ErrorIs(t, result.Error, edgeidentity.ErrInvalidMetadata)
	result = selectReturnedPaths(QueryResult{Paths: []Path{path, path}}, Policy{ReturnMode: querypolicy.ReturnShortestPair})
	require.ErrorIs(t, result.Error, edgeidentity.ErrInvalidMetadata)
}

// TestQueryRejectsUnidentifiableEvidence propagates malformed metadata through the public query boundary.
func TestQueryRejectsUnidentifiableEvidence(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"a", "b"} {
		require.NoError(t, graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}))
	}
	require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls,
		Origin: basetypes.OriginASTResolved, Meta: map[string]any{"invalid": make(chan int)}}))
	result, err := newEngine(graph).QueryContext(ctx, QueryRequest{Starts: []string{"a"}, Targets: []string{"b"},
		Policy: Policy{Profile: basetypes.FlowCall}})
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	require.ErrorIs(t, result.Error, edgeidentity.ErrInvalidMetadata)
	require.Empty(t, result.Paths)
}
