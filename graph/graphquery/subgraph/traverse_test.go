package subgraph_test

import (
	"context"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/subgraph"
	"github.com/winezer0/parser/basetypes"
)

// TestTraverseContextDirections verifies forward, backward, and bidirectional traversal.
func TestTraverseContextDirections(t *testing.T) {
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(context.Background(), testNodes(), testEdges()))
	tests := []struct {
		name      string
		start     string
		direction subgraph.TraversalDirection
		wantNodes []string
	}{
		{name: "forward", start: "a", direction: subgraph.DirectionForward, wantNodes: []string{"a", "b", "c"}},
		{name: "backward", start: "c", direction: subgraph.DirectionBackward, wantNodes: []string{"a", "b", "c"}},
		{name: "both", start: "b", direction: subgraph.DirectionBoth, wantNodes: []string{"a", "b", "c"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := subgraph.TraverseContext(context.Background(), reader, subgraph.Request{
				StartID: test.start, Direction: test.direction, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, MaxDepth: 3,
			})
			require.NoError(t, err)
			require.Equal(t, test.wantNodes, sortedNodeIDs(result.Nodes))
			require.False(t, result.Truncated)
		})
	}
}

// TestTraverseContextAppliesBoundsAndFilters verifies traversal budgets and canonical filters.
func TestTraverseContextAppliesBoundsAndFilters(t *testing.T) {
	reader := graph_memory.New()
	nodes := append(testNodes(), &basetypes.Node{ID: "d", Kind: basetypes.KindFunction})
	edges := append(testEdges(), &basetypes.Edge{From: "a", To: "d", Kind: basetypes.EdgeReads, Origin: basetypes.OriginSpeculative})
	require.NoError(t, reader.AddBatchContext(context.Background(), nodes, edges))
	result, err := subgraph.TraverseContext(context.Background(), reader, subgraph.Request{
		StartID: "a", EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, MaxDepth: 3, MaxNodes: 2,
		Confidence: graphConfidence(basetypes.OriginASTResolved),
	})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, sortedNodeIDs(result.Nodes))
	require.True(t, result.Truncated)
	require.Equal(t, []string{"a->b:calls", "b->c:calls"}, edgeKeys(result.Edges))
}

// TestTraverseContextProjectionMode verifies explicit query-only projection selection.
func TestTraverseContextProjectionMode(t *testing.T) {
	reader := graph_memory.New()
	route := &basetypes.Node{
		ID: "route", Kind: basetypes.KindContract,
		Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)},
	}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction}
	require.NoError(t, reader.AddBatchContext(context.Background(), []*basetypes.Node{route, handler}, []*basetypes.Edge{{
		From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved,
	}}))
	request := subgraph.Request{
		StartID: route.ID, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler}, MaxDepth: 1,
	}
	persisted, err := subgraph.TraverseContext(context.Background(), reader, request)
	require.NoError(t, err)
	require.Empty(t, persisted.Edges)
	request.ProjectionMode = subgraph.ProjectionStandard
	projected, err := subgraph.TraverseContext(context.Background(), reader, request)
	require.NoError(t, err)
	require.Equal(t, []string{"route->handler:route_to_handler"}, edgeKeys(projected.Edges))
	require.Equal(t, []string{"handler", "route"}, sortedNodeIDs(projected.Nodes))
}

// TestTraverseContextReaderParity verifies Memory and SQLite return identical subgraphs.
func TestTraverseContextReaderParity(t *testing.T) {
	ctx := context.Background()
	memory := graph_memory.New()
	sqlite, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "subgraph.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
	nodes, edges := testNodes(), testEdges()
	require.NoError(t, memory.AddBatchContext(ctx, nodes, edges))
	require.NoError(t, sqlite.AddBatchContext(ctx, nodes, edges))
	request := subgraph.Request{StartID: "a", Direction: subgraph.DirectionForward, MaxDepth: 3}
	memoryResult, err := subgraph.TraverseContext(ctx, memory, request)
	require.NoError(t, err)
	sqliteResult, err := subgraph.TraverseContext(ctx, sqlite, request)
	require.NoError(t, err)
	require.Equal(t, resultSnapshot(memoryResult), resultSnapshot(sqliteResult))
}

// TestTraverseContextRejectsInvalidInput verifies context, reader, and mode validation.
func TestTraverseContextRejectsInvalidInput(t *testing.T) {
	reader := graph_memory.New()
	_, err := subgraph.TraverseContext(nil, reader, subgraph.Request{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = subgraph.TraverseContext(context.Background(), nil, subgraph.Request{})
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
	_, err = subgraph.TraverseContext(context.Background(), reader, subgraph.Request{Direction: "sideways"})
	require.ErrorContains(t, err, "unsupported direction")
	_, err = subgraph.TraverseContext(context.Background(), reader, subgraph.Request{ProjectionMode: "custom"})
	require.ErrorContains(t, err, "unsupported projection mode")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = subgraph.TraverseContext(cancelled, reader, subgraph.Request{})
	require.ErrorIs(t, err, context.Canceled)
}

// testNodes returns the deterministic traversal fixture nodes.
func testNodes() []*basetypes.Node {
	return []*basetypes.Node{
		{ID: "a", Kind: basetypes.KindFunction},
		{ID: "b", Kind: basetypes.KindFunction},
		{ID: "c", Kind: basetypes.KindFunction},
	}
}

// testEdges returns the deterministic traversal fixture edges.
func testEdges() []*basetypes.Edge {
	return []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "b", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}
}

// graphConfidence creates an origin-only query filter.
func graphConfidence(origin string) graphquery.ConfidenceFilter {
	return graphquery.ConfidenceFilter{Origins: []string{origin}}
}

type snapshot struct {
	nodes     []string
	edges     []string
	depth     int
	truncated bool
}

// resultSnapshot normalizes a traversal result for backend comparison.
func resultSnapshot(result subgraph.Result) snapshot {
	return snapshot{nodes: sortedNodeIDs(result.Nodes), edges: edgeKeys(result.Edges), depth: result.Depth, truncated: result.Truncated}
}

// sortedNodeIDs returns deterministic node identities.
func sortedNodeIDs(nodes []*basetypes.Node) []string {
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node != nil {
			result = append(result, node.ID)
		}
	}
	sort.Strings(result)
	return result
}

// edgeKeys returns deterministic edge identities.
func edgeKeys(edges []*basetypes.Edge) []string {
	result := make([]string, 0, len(edges))
	for _, edge := range edges {
		if edge != nil {
			result = append(result, edge.From+"->"+edge.To+":"+string(edge.Kind))
		}
	}
	sort.Strings(result)
	return result
}
