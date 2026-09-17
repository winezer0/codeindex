package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryRelationsUsesCanonicalCallTraversal(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeValueFlow})
	result, err := mustEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{NodeID: "source", Budget: Budget{MaxDepth: 3}})
	require.NoError(t, err)
	require.False(t, result.Truncation.Truncated)
	require.Len(t, result.Edges, 2)
	require.Equal(t, "source", result.Edges[0].From)
	require.Equal(t, "middle", result.Edges[0].To)
	require.Equal(t, "middle", result.Edges[1].From)
	require.Equal(t, "sink", result.Edges[1].To)
}
func TestQueryRelationsReversePreservesEdgeDirection(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})
	result, err := mustEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{NodeID: "sink", Budget: Budget{MaxDepth: 2}, Reverse: true})
	require.NoError(t, err)
	require.Len(t, result.Edges, 2)
	require.Equal(t, "middle", result.Edges[0].From)
	require.Equal(t, "sink", result.Edges[0].To)
	require.Equal(t, "source", result.Edges[1].From)
	require.Equal(t, "middle", result.Edges[1].To)
}

func TestQueryRelationsProjectsRouteInBothDirections(t *testing.T) {
	graph := graph_memory.New()
	route := &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{
		basetypes.MetaContractType: basetypes.ContractHTTP,
		basetypes.MetaRole:         string(basetypes.ContractRoleProvider),
	}}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction}
	require.NoError(t, graph.AddBatchContext(context.Background(), []*basetypes.Node{route, handler}, []*basetypes.Edge{{
		From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved,
	}}))
	engine := mustEngine(t, graph)
	forward, err := engine.QueryRelations(context.Background(), RelationQueryRequest{NodeID: route.ID, Profile: basetypes.FlowCall})
	require.NoError(t, err)
	require.Len(t, forward.Edges, 1)
	require.Equal(t, "route", forward.Edges[0].From)
	require.Equal(t, "handler", forward.Edges[0].To)
	require.Equal(t, basetypes.EdgeRouteToHandler, forward.Edges[0].Kind)
	reverse, err := engine.QueryRelations(context.Background(), RelationQueryRequest{NodeID: handler.ID, Profile: basetypes.FlowCall, Reverse: true})
	require.NoError(t, err)
	require.Len(t, reverse.Edges, 1)
	require.Equal(t, "route", reverse.Edges[0].From)
	require.Equal(t, "handler", reverse.Edges[0].To)
	require.Equal(t, basetypes.EdgeRouteToHandler, reverse.Edges[0].Kind)
}
func TestQueryRelationsPreservesCancellationAndBudget(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeCalls})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := mustEngine(t, graph).QueryRelations(ctx, RelationQueryRequest{NodeID: "source"})
	require.ErrorIs(t, err, context.Canceled)
	result, err := mustEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{NodeID: "source", Budget: Budget{MaxEdges: 1}})
	require.NoError(t, err)
	require.Len(t, result.Edges, 1)
	require.True(t, result.Truncation.Truncated)
	require.Equal(t, Truncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxEdges}, ScannedNodes: 1, ScannedEdges: 1}, result.Truncation)
}

func TestQueryRelationsEnforcesScopeBeforeTraversal(t *testing.T) {
	graph := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction, WorkspaceID: "workspace-a"},
		{ID: "outside", Kind: basetypes.KindFunction, WorkspaceID: "workspace-b"},
		{ID: "hidden", Kind: basetypes.KindFunction, WorkspaceID: "workspace-a"},
	}
	edges := []*basetypes.Edge{
		{From: "root", To: "outside", Kind: basetypes.EdgeCalls},
		{From: "outside", To: "hidden", Kind: basetypes.EdgeCalls},
	}
	require.NoError(t, graph.AddBatchContext(context.Background(), nodes, edges))
	result, err := mustEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{
		NodeID: "root", Profile: basetypes.FlowCall, Budget: Budget{MaxDepth: 3}, Scope: NodeScope{WorkspaceID: "workspace-a"},
	})
	require.NoError(t, err)
	require.Empty(t, result.Edges)
}

func TestQueryRelationsReadsFrontiersInBatch(t *testing.T) {
	ctx := context.Background()
	reader := &countingQueryReader{Graph: graph_memory.New()}
	for _, id := range []string{"root", "left", "right", "left.leaf", "right.leaf"} {
		require.NoError(t, reader.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}))
	}
	require.NoError(t, reader.AddBatchContext(ctx, nil, []*basetypes.Edge{
		{From: "root", To: "left", Kind: basetypes.EdgeCalls},
		{From: "root", To: "right", Kind: basetypes.EdgeCalls},
		{From: "left", To: "left.leaf", Kind: basetypes.EdgeCalls},
		{From: "right", To: "right.leaf", Kind: basetypes.EdgeCalls},
	}))
	result, err := mustEngine(t, reader).QueryRelations(ctx, RelationQueryRequest{NodeID: "root", Budget: Budget{MaxDepth: 2}})
	require.NoError(t, err)
	require.Len(t, result.Edges, 4)
	require.Zero(t, reader.outSingle)
	require.Contains(t, reader.outBatchSizes, 2)
}
