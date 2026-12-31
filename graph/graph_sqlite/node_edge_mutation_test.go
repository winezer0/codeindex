package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestEnsureResolvedTargetAndRetargetEdgeIsAtomic(t *testing.T) {
	ctx := context.Background()
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	source := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go", StartLine: 1}
	source.InitNodeID()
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

func TestEnsureResolvedTargetAndRetargetEdgeKeepsNativeTargetOnWriteFailure(t *testing.T) {
	ctx := t.Context()
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	source := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", FilePath: "fixture.go", StartLine: 1}
	source.InitNodeID()
	require.NoError(t, store.AddNodeContext(ctx, source))
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Missing", Language: basetypes.LanguageGo}
	unresolved.ID = unresolved.NativeNodeID()
	edge := &basetypes.Edge{From: source.ID, To: unresolved.ID, Kind: basetypes.EdgeCalls,
		SourceFile: source.FilePath, Line: 2, ResolutionState: basetypes.ResolutionUnresolved, UnresolvedTarget: unresolved.Clone()}
	require.NoError(t, store.AddEdgeContext(ctx, edge))
	before := graph_store.CloneEdge(edge)
	_, err = store.db.ExecContext(ctx, `CREATE TRIGGER fail_edge_retarget BEFORE INSERT ON edges
		BEGIN SELECT RAISE(ABORT, 'fixture retarget failure'); END`)
	require.NoError(t, err)
	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Target", FilePath: source.FilePath, StartLine: 10}
	changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, store, target, edge)
	require.ErrorContains(t, err, "fixture retarget failure")
	require.False(t, changed)
	require.Equal(t, before, edge)
	require.Nil(t, graph_testutil.Node(t, ctx, store, target.ID))
	require.Equal(t, []*basetypes.Edge{before}, graph_testutil.OutEdges(t, ctx, store, source.ID))

	_, err = store.db.ExecContext(ctx, `DROP TRIGGER fail_edge_retarget`)
	require.NoError(t, err)
	changed, err = graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, store, target, edge)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, target.ID, edge.To)
	require.Nil(t, edge.UnresolvedTarget)
}

func TestNativeNodeUpsertChecksExistingIdentity(t *testing.T) {
	ctx := t.Context()
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", WorkspaceID: "workspace",
		RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Language: basetypes.LanguageGo}
	node.ID = node.IdentityTarget().NativeNodeID()
	require.NoError(t, store.AddNodeContext(ctx, node))

	// Simulate a different existing identity at the same key without relying on a natural collision.
	_, err = store.db.ExecContext(ctx, `UPDATE nodes SET name='Existing' WHERE id=?`, node.ID)
	require.NoError(t, err)
	peer := graph_store.CloneNode(node)
	peer.Name = "Peer"
	peer.ID = peer.IdentityTarget().NativeNodeID()
	require.ErrorIs(t, store.AddBatchContext(ctx, []*basetypes.Node{peer, node}, nil), graph_store.ErrNativeNodeCollision)
	require.Nil(t, graph_testutil.Node(t, ctx, store, peer.ID))
	require.Equal(t, "Existing", graph_testutil.Node(t, ctx, store, node.ID).Name)
}

func TestShadowLoadChecksNativeEndpointExistence(t *testing.T) {
	ctx := t.Context()
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer store.Close()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", WorkspaceID: "workspace",
		RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Language: basetypes.LanguageGo}
	node.ID = node.IdentityTarget().NativeNodeID()
	targetNode := graph_store.CloneNode(node)
	targetNode.Name = "Target"
	targetNode.ID = targetNode.IdentityTarget().NativeNodeID()

	require.NoError(t, store.BeginShadowLoadContext(ctx))
	require.NoError(t, store.AddShadowBatchContext(ctx, []*basetypes.Node{node}, nil))
	edge := &basetypes.Edge{From: node.ID, To: targetNode.ID, Kind: basetypes.EdgeCalls}
	require.ErrorIs(t, store.AddShadowBatchContext(ctx, nil, []*basetypes.Edge{edge}), graph_store.ErrPersistedEdgeEndpoint)
	require.NoError(t, store.AbortShadowLoadContext(ctx))
	require.Nil(t, graph_testutil.Node(t, ctx, store, node.ID))

	require.NoError(t, store.BeginShadowLoadContext(ctx))
	require.NoError(t, store.AddShadowBatchContext(ctx, []*basetypes.Node{node, targetNode}, nil))
	require.NoError(t, store.AddShadowBatchContext(ctx, nil, []*basetypes.Edge{edge}))
	require.NoError(t, store.FinishShadowLoadContext(ctx))
	require.Equal(t, targetNode.ID, graph_testutil.OutEdges(t, ctx, store, node.ID)[0].To)
}
