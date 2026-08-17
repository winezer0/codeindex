package graphquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryRelationsUsesCanonicalCallTraversal(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNode(&basetypes.Node{ID: id, Kind: basetypes.KindFunction})
	}
	graph.AddEdge(&basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdge(&basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})
	graph.AddEdge(&basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeValueFlow})

	result, err := mustQueryEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{NodeID: "source", MaxDepth: 3})
	require.NoError(t, err)
	require.False(t, result.Truncated)
	require.Len(t, result.Edges, 2)
	require.Equal(t, "middle", result.Edges[0].From)
	require.Equal(t, "sink", result.Edges[0].To)
	require.Equal(t, "source", result.Edges[1].From)
	require.Equal(t, "middle", result.Edges[1].To)
}

func TestQueryRelationsReversePreservesEdgeDirection(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNode(&basetypes.Node{ID: id, Kind: basetypes.KindFunction})
	}
	graph.AddEdge(&basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdge(&basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})

	result, err := mustQueryEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{NodeID: "sink", MaxDepth: 2, Reverse: true})
	require.NoError(t, err)
	require.Len(t, result.Edges, 2)
	require.Equal(t, "middle", result.Edges[0].From)
	require.Equal(t, "sink", result.Edges[0].To)
	require.Equal(t, "source", result.Edges[1].From)
	require.Equal(t, "middle", result.Edges[1].To)
}

func TestQueryRelationsPreservesCancellationAndBudget(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNode(&basetypes.Node{ID: "sink", Kind: basetypes.KindFunction})
	graph.AddEdge(&basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeCalls})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := mustQueryEngine(t, graph).QueryRelations(ctx, RelationQueryRequest{NodeID: "source"})
	require.ErrorIs(t, err, context.Canceled)

	result, err := mustQueryEngine(t, graph).QueryRelations(context.Background(), RelationQueryRequest{NodeID: "source", MaxEdges: 1})
	require.NoError(t, err)
	require.Len(t, result.Edges, 1)
	require.True(t, result.Truncated)
}
