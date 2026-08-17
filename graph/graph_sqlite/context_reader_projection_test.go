package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestContextEdgeBatchUsesOneLogicalResultPerNode(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "batch.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.AddBatch(
		[]*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		[]*basetypes.Edge{{From: "a", To: "b"}, {From: "a", To: "c"}, {From: "c", To: "a"}},
	)

	out, err := store.GetOutEdgesByNodeIDsContext(context.Background(), []string{"a", "b", "a", "missing"})
	require.NoError(t, err)
	require.Len(t, out["a"], 2)
	require.Empty(t, out["b"])
	require.Empty(t, out["missing"])

	in, err := store.GetInEdgesByNodeIDsContext(context.Background(), []string{"a", "b", "c"})
	require.NoError(t, err)
	require.Len(t, in["a"], 1)
	require.Len(t, in["b"], 1)
	require.Len(t, in["c"], 1)
}

func TestProjectionInputsContextReadsOneSQLiteSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "projection.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.AddBatch(
		[]*basetypes.Node{{ID: "a"}, {ID: "b"}},
		[]*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}},
	)

	nodes, edges, err := store.ProjectionInputsContext(context.Background())
	require.NoError(t, err)
	require.Len(t, nodes, 2)
	require.Len(t, edges, 1)
	require.Equal(t, "a", edges[0].From)
	require.Equal(t, "b", edges[0].To)
}
