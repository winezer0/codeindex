package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestSnapshotReaderBoundaries checks complete batches, missing IDs and cancellation on every reader entry.
func TestSnapshotReaderBoundaries(t *testing.T) {
	node := &basetypes.Node{Name: "f", Kind: basetypes.KindFunction, FilePath: "source.go"}
	node.InitNodeID()
	edge := &basetypes.Edge{From: node.ID, To: node.ID, Kind: basetypes.EdgeCalls}
	reader := resolverContextReader{&ResolverContext{
		nodeByID: map[string]*basetypes.Node{node.ID: node}, edges: []*basetypes.Edge{edge},
		outEdgesByNode: map[string][]*basetypes.Edge{node.ID: {edge}},
		inEdgesByNode:  map[string][]*basetypes.Edge{node.ID: {edge}},
	}}
	ctx := t.Context()
	nodes, err := reader.GetNodesByIDsContext(ctx, []string{node.ID, "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string]*basetypes.Node{node.ID: node}, nodes)
	all, err := reader.AllNodesContext(ctx)
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Node{node}, all)
	edges, err := reader.AllEdgesContext(ctx)
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Edge{edge}, edges)
	edges[0] = nil
	require.Equal(t, edge, reader.ctx.edges[0])
	for _, read := range []func(context.Context, []string) (map[string][]*basetypes.Edge, error){reader.GetOutEdgesByNodeIDsContext, reader.GetInEdgesByNodeIDsContext} {
		got, err := read(ctx, []string{node.ID, "missing"})
		require.NoError(t, err)
		require.Equal(t, map[string][]*basetypes.Edge{node.ID: {edge}, "missing": nil}, got)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = reader.GetNodeContext(canceled, node.ID)
	require.ErrorIs(t, err, context.Canceled)
	_, err = reader.GetNodesByIDsContext(canceled, []string{node.ID})
	require.ErrorIs(t, err, context.Canceled)
	_, err = reader.AllNodesContext(canceled)
	require.ErrorIs(t, err, context.Canceled)
	_, err = reader.AllEdgesContext(canceled)
	require.ErrorIs(t, err, context.Canceled)
	for _, read := range []func(context.Context, []string) (map[string][]*basetypes.Edge, error){reader.GetOutEdgesByNodeIDsContext, reader.GetInEdgesByNodeIDsContext} {
		got, err := read(canceled, []string{node.ID})
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, got)
	}
}
