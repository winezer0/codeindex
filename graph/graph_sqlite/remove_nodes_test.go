package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestRemoveNodesByIDContextRemovesNodeAndTouchingEdges(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	ctx := context.Background()
	require.NoError(t, store.AddBatchContext(ctx,
		[]*basetypes.Node{{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller"}, {ID: "synthetic", Kind: basetypes.KindFunction, Name: "Synthetic"}},
		[]*basetypes.Edge{{From: "caller", To: "synthetic", Kind: basetypes.EdgeCalls}},
	))

	nodes, edges, err := store.RemoveNodesByIDContext(ctx, []string{"synthetic"})
	require.NoError(t, err)
	require.Equal(t, 1, nodes)
	require.Equal(t, 1, edges)
	removed, err := store.GetNodeContext(ctx, "synthetic")
	require.NoError(t, err)
	require.Nil(t, removed)
	out, err := store.GetOutEdgesContext(ctx, "caller")
	require.NoError(t, err)
	require.Empty(t, out)
}
