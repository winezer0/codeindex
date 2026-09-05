package graphtraverse_test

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
	"github.com/winezer0/codeindex/graph/graphquery/graphtraverse"
	"github.com/winezer0/parser/basetypes"
)

// TestTraverseContextDirections verifies forward, backward, and bidirectional traversal.
func TestTraverseContextDirections(t *testing.T) {
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(context.Background(), testNodes(), testEdges()))
	tests := []struct {
		name      string
		start     string
		direction graphtraverse.TraversalDirection
		wantNodes []string
	}{
		{name: "forward", start: "a", direction: graphtraverse.DirectionForward, wantNodes: []string{"a", "b", "c"}},
		{name: "backward", start: "c", direction: graphtraverse.DirectionBackward, wantNodes: []string{"a", "b", "c"}},
		{name: "both", start: "b", direction: graphtraverse.DirectionBoth, wantNodes: []string{"a", "b", "c"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{
				StartID: test.start, Direction: test.direction, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: graphquery.Budget{MaxDepth: 3},
			})
			require.NoError(t, err)
			require.Equal(t, test.wantNodes, sortedNodeIDs(result.Nodes))
			require.False(t, result.Truncation.Truncated)
		})
	}
}

// TestTraverseContextAppliesBoundsAndFilters verifies traversal budgets and canonical filters.
func TestTraverseContextAppliesBoundsAndFilters(t *testing.T) {
	reader := graph_memory.New()
	nodes := append(testNodes(), &basetypes.Node{ID: "d", Kind: basetypes.KindFunction})
	edges := append(testEdges(), &basetypes.Edge{From: "a", To: "d", Kind: basetypes.EdgeReads, Origin: basetypes.OriginSpeculative})
	require.NoError(t, reader.AddBatchContext(context.Background(), nodes, edges))
	result, err := graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{
		StartID: "a", EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: graphquery.Budget{MaxDepth: 3, MaxNodes: 2},
		Confidence: graphConfidence(basetypes.OriginASTResolved),
	})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, sortedNodeIDs(result.Nodes))
	require.True(t, result.Truncation.Truncated)
	require.Equal(t, graphquery.Truncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxNodes}, ScannedNodes: 2, ScannedEdges: 2, Depth: 2}, result.Truncation)
	require.Equal(t, []string{"a->b:calls"}, edgeKeys(result.Edges))
}

// TestTraverseContextAppliesEdgeBounds verifies edge and per-node fanout limits.
func TestTraverseContextAppliesEdgeBounds(t *testing.T) {
	reader := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls},
	}
	require.NoError(t, reader.AddBatchContext(context.Background(), nodes, edges))
	tests := []struct {
		name   string
		budget graphquery.Budget
		reason string
		depth  int
	}{
		{name: "max edges", budget: graphquery.Budget{MaxEdges: 1}, reason: graphquery.TruncationMaxEdges, depth: 1},
		{name: "max fanout", budget: graphquery.Budget{MaxFanout: 1}, reason: graphquery.TruncationMaxFanout, depth: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{StartID: "a", Budget: test.budget})
			require.NoError(t, err)
			require.Equal(t, []string{"a", "b"}, sortedNodeIDs(result.Nodes))
			require.Equal(t, []string{"a->b:calls"}, edgeKeys(result.Edges))
			require.Equal(t, graphquery.Truncation{Truncated: true, Reasons: []string{test.reason}, ScannedNodes: 2, ScannedEdges: 2, Depth: test.depth}, result.Truncation)
		})
	}
}

// TestTraverseContextDepthBoundary verifies exact and truncated depth limits.
func TestTraverseContextDepthBoundary(t *testing.T) {
	tests := []struct {
		name       string
		nodes      []*basetypes.Node
		edges      []*basetypes.Edge
		truncation graphquery.Truncation
	}{
		{
			name:       "leaf at boundary",
			nodes:      []*basetypes.Node{{ID: "a"}, {ID: "b"}},
			edges:      []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}},
			truncation: graphquery.Truncation{ScannedNodes: 2, ScannedEdges: 1, Depth: 1},
		},
		{
			name:       "next hop beyond boundary",
			nodes:      []*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
			edges:      []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}, {From: "b", To: "c", Kind: basetypes.EdgeCalls}},
			truncation: graphquery.Truncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxDepth}, ScannedNodes: 2, ScannedEdges: 2, Depth: 1},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := graph_memory.New()
			require.NoError(t, reader.AddBatchContext(context.Background(), test.nodes, test.edges))
			result, err := graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{StartID: "a", Budget: graphquery.Budget{MaxDepth: 1}})
			require.NoError(t, err)
			require.Equal(t, test.truncation, result.Truncation)
		})
	}
}

// TestTraverseContextSharesEdgeBudgetWithDepthProbe verifies one global scan sentinel.
func TestTraverseContextSharesEdgeBudgetWithDepthProbe(t *testing.T) {
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(context.Background(), testNodes(), testEdges()))
	result, err := graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{
		StartID: "a", Budget: graphquery.Budget{MaxDepth: 1, MaxEdges: 1},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, sortedNodeIDs(result.Nodes))
	require.Equal(t, []string{"a->b:calls"}, edgeKeys(result.Edges))
	require.Equal(t, graphquery.Truncation{
		Truncated: true, Reasons: []string{graphquery.TruncationMaxEdges, graphquery.TruncationMaxDepth},
		ScannedNodes: 2, ScannedEdges: 2, Depth: 1,
	}, result.Truncation)
}

// TestTraverseContextExactEdgeBudgetDoesNotTruncate verifies exact completion needs no sentinel.
func TestTraverseContextExactEdgeBudgetDoesNotTruncate(t *testing.T) {
	reader := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "a"}, {ID: "b"}}
	edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}}
	require.NoError(t, reader.AddBatchContext(context.Background(), nodes, edges))
	result, err := graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{
		StartID: "a", Budget: graphquery.Budget{MaxDepth: 2, MaxEdges: 1},
	})
	require.NoError(t, err)
	require.Equal(t, graphquery.Truncation{ScannedNodes: 2, ScannedEdges: 1, Depth: 2}, result.Truncation)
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
	request := graphtraverse.Request{
		StartID: route.ID, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler}, Budget: graphquery.Budget{MaxDepth: 1},
	}
	persisted, err := graphtraverse.TraverseContext(context.Background(), reader, request)
	require.NoError(t, err)
	require.Empty(t, persisted.Edges)
	request.ProjectionMode = graphtraverse.ProjectionStandard
	projected, err := graphtraverse.TraverseContext(context.Background(), reader, request)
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
	request := graphtraverse.Request{StartID: "a", Direction: graphtraverse.DirectionForward, Budget: graphquery.Budget{MaxDepth: 3}}
	memoryResult, err := graphtraverse.TraverseContext(ctx, memory, request)
	require.NoError(t, err)
	sqliteResult, err := graphtraverse.TraverseContext(ctx, sqlite, request)
	require.NoError(t, err)
	require.Equal(t, resultSnapshot(memoryResult), resultSnapshot(sqliteResult))
	request.Budget = graphquery.Budget{MaxDepth: 1, MaxEdges: 1}
	memoryResult, err = graphtraverse.TraverseContext(ctx, memory, request)
	require.NoError(t, err)
	sqliteResult, err = graphtraverse.TraverseContext(ctx, sqlite, request)
	require.NoError(t, err)
	require.Equal(t, resultSnapshot(memoryResult), resultSnapshot(sqliteResult))
}

// TestTraverseContextRejectsInvalidInput verifies context, reader, and mode validation.
func TestTraverseContextRejectsInvalidInput(t *testing.T) {
	reader := graph_memory.New()
	_, err := graphtraverse.TraverseContext(nil, reader, graphtraverse.Request{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = graphtraverse.TraverseContext(context.Background(), nil, graphtraverse.Request{})
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
	_, err = graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{Direction: "sideways"})
	require.ErrorContains(t, err, "unsupported direction")
	_, err = graphtraverse.TraverseContext(context.Background(), reader, graphtraverse.Request{ProjectionMode: "custom"})
	require.ErrorContains(t, err, "unsupported projection mode")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = graphtraverse.TraverseContext(cancelled, reader, graphtraverse.Request{})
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
	nodes      []string
	edges      []string
	truncation graphquery.Truncation
}

// resultSnapshot normalizes a traversal result for backend comparison.
func resultSnapshot(result graphtraverse.Result) snapshot {
	return snapshot{nodes: sortedNodeIDs(result.Nodes), edges: edgeKeys(result.Edges), truncation: result.Truncation}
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
