package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestAdjacencyQueryReadsIncidentEdgesAndHonorsCancellation checks the in-memory reference capability.
func TestAdjacencyQueryReadsIncidentEdgesAndHonorsCancellation(t *testing.T) {
	g := New()
	call := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}
	require.NoError(t, g.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a"}, {ID: "b"}}, []*basetypes.Edge{call, {From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}}))
	for _, incoming := range []bool{false, true} {
		id := "a"
		if incoming {
			id = "b"
		}
		got, err := g.QueryAdjacencyContext(t.Context(), graph_store.AdjacencyQuery{NodeIDs: []string{id, id, "missing"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Incoming: incoming})
		require.NoError(t, err)
		require.Equal(t, map[string][]*basetypes.Edge{id: {call}, "missing": nil}, got)
	}
	all, err := g.GetOutEdgesByNodeIDsContext(t.Context(), []string{"a"})
	require.NoError(t, err)
	got, err := g.QueryAdjacencyContext(t.Context(), graph_store.AdjacencyQuery{NodeIDs: []string{"a"}})
	require.NoError(t, err)
	require.Equal(t, all, got)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = g.QueryAdjacencyContext(ctx, graph_store.AdjacencyQuery{NodeIDs: []string{"a"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	require.ErrorIs(t, err, context.Canceled)
	_, err = g.QueryAdjacencyContext(nil, graph_store.AdjacencyQuery{})
	require.Error(t, err)
}
