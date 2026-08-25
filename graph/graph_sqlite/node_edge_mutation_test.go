package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestEnsureResolvedTargetAndRetargetEdgeIsAtomic(t *testing.T) {
	ctx := context.Background()
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()

	source := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go", StartLine: 1}
	source.InitID()
	require.NoError(t, store.AddNodeContext(ctx, source))
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Missing"}).ToNodeID()
	edge := &basetypes.Edge{From: source.ID, To: unresolved, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 2}
	require.NoError(t, store.AddEdgeContext(ctx, edge))

	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Target", FilePath: "main.go", StartLine: 10}
	changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, store, target, edge)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, target.ID, edge.To)
	require.NotNil(t, graph_testutil.Node(t, ctx, store, target.ID))
	require.Len(t, graph_testutil.OutEdges(t, ctx, store, source.ID), 1)
	require.NotEqual(t, unresolved, graph_testutil.OutEdges(t, ctx, store, source.ID)[0].To)
	require.NoError(t, store.VerifyEdgeIdentitiesContext(ctx))
}

func TestEnsureResolvedTargetAndRetargetEdgeKeepsStateOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()

	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Target"}
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls}
	changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, store, target, edge)
	require.Error(t, err)
	require.False(t, changed)
	require.Equal(t, "old", edge.To)
	require.Nil(t, graph_testutil.Node(t, context.Background(), store, target.ID))
}
