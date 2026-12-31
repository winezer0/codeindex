package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeOrdinalsLifecycle verifies allocation, replacement, leases and deletion.
func TestNodeOrdinalsLifecycle(t *testing.T) {
	ctx := context.Background()
	g := New()
	a := &basetypes.Node{ID: "a"}
	b := &basetypes.Node{ID: "b"}
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{b, a}, nil))
	before, ordinals, err := g.NodeOrdinalsContext(ctx, []string{"a", "b", "a", "missing"})
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2, 1, 0}, ordinals)

	staging, err := g.CloneContext(ctx)
	require.NoError(t, err)
	_, _, err = staging.RemoveNodesByIDContext(ctx, []string{"a", "b"})
	require.NoError(t, err)
	require.NoError(t, staging.AddNodeContext(ctx, a))
	require.NoError(t, g.ReplaceFromContext(ctx, staging))
	require.NoError(t, g.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		view := reader.(graph_store.NodeOrdinalReader)
		after, ids, err := view.NodeIDsByOrdinalContext(ctx, []int64{1, 2, 1})
		require.NoError(t, err)
		require.Equal(t, before.Namespace, after.Namespace)
		require.NotEqual(t, before.Snapshot, after.Snapshot)
		require.Equal(t, []string{"a", "", "a"}, ids)
		return nil
	}))
	require.NoError(t, g.AddNodeContext(ctx, b))
	_, ordinals, err = g.NodeOrdinalsContext(ctx, []string{"b"})
	require.NoError(t, err)
	require.Equal(t, []int64{3}, ordinals)
}
