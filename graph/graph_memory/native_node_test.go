package graph_memory

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestNativeNodeBatchChecksExistingIdentity(t *testing.T) {
	ctx := t.Context()
	graph := New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Caller", WorkspaceID: "workspace",
		RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Language: basetypes.LanguageGo}
	node.ID = node.IdentityTarget().NativeNodeID()
	require.NoError(t, graph.AddNodeContext(ctx, graph_store.CloneNode(node)))

	// Simulate an existing structurally different record at the same key.
	shard := graph.shardFor(node.ID)
	shard.mu.Lock()
	shard.nodes[node.ID].Name = "Existing"
	shard.mu.Unlock()
	peer := graph_store.CloneNode(node)
	peer.Name = "Peer"
	peer.ID = peer.IdentityTarget().NativeNodeID()
	require.ErrorIs(t, graph.AddBatchContext(ctx, []*basetypes.Node{peer, node}, nil), graph_store.ErrNativeNodeCollision)
	require.Nil(t, graph.getNode(peer.ID))
	require.Equal(t, "Existing", graph.getNode(node.ID).Name)
}
