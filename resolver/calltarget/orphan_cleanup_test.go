package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestCleanupOrphanSyntheticNodesRemovesOnlyUntargetedNodes(t *testing.T) {
	g := graph_memory.New()
	keep := &basetypes.Node{ID: "keep", Kind: basetypes.KindFunction, Name: "Keep", Meta: map[string]any{basetypes.MetaSynthetic: true}}
	drop := &basetypes.Node{ID: "drop", Kind: basetypes.KindFunction, Name: "Drop", Meta: map[string]any{basetypes.MetaSynthetic: true}}
	candidate := &basetypes.Node{ID: "candidate", Kind: basetypes.KindMethod, Name: "Write", Meta: map[string]any{basetypes.MetaSynthetic: true, basetypes.MetaCandidate: true}}
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller"}
	require.NoError(t, g.AddBatchContext(context.Background(), []*basetypes.Node{caller, keep, drop, candidate}, []*basetypes.Edge{{From: "caller", To: "keep", Kind: basetypes.EdgeCalls}}))
	removed, err := New(g).cleanupOrphanSyntheticNodes(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, removed)
	node, err := g.GetNodeContext(context.Background(), "drop")
	require.NoError(t, err)
	require.Nil(t, node)
	node, err = g.GetNodeContext(context.Background(), "keep")
	require.NoError(t, err)
	require.NotNil(t, node)
	node, err = g.GetNodeContext(context.Background(), "candidate")
	require.NoError(t, err)
	require.NotNil(t, node)
}
