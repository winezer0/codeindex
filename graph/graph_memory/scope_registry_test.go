package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestNodeWriteRegistersScope(t *testing.T) {
	g := New()
	scopeID, err := scope.BuildScopeID("ws", "prefix", "services/api")
	require.NoError(t, err)
	value := scope.CodeScope{ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "prefix", ProjectID: "services/api", IdentityVersion: scope.IdentityVersion}
	context := context.Background()
	require.NoError(t, g.AddNodeContext(context, canonicalMemoryTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", ScopeID: value.ScopeID, WorkspaceID: value.WorkspaceID, RepoPrefix: value.RepoPrefix, ProjectID: value.ProjectID})))
	got, found, err := g.GetScopeContext(context, value.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, value, got)
}
func TestNodeWriteRejectsInvalidScope(t *testing.T) {
	g := New()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", "services/api")
	require.NoError(t, err)
	err = g.AddNodeContext(ctx, canonicalMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Run",
		ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "other-repo", ProjectID: "services/api",
	}))
	require.Error(t, err)
	node, err := g.GetNodeContext(ctx, "invalid-scope-node")
	require.NoError(t, err)
	require.Nil(t, node)
}
func TestNodeWriteRejectsUnscopedAfterScopedWrite(t *testing.T) {
	g := New()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, g.AddNodeContext(ctx, canonicalMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})))
	err = g.AddNodeContext(ctx, &basetypes.Node{ID: "unscoped", Kind: basetypes.KindFunction, WorkspaceID: "ws"})
	require.ErrorContains(t, err, "scope ID is required")
}
func TestNodeWriteRejectsMismatchedCanonicalScope(t *testing.T) {
	g := New()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	id := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: "other-scope", IsResolved: true,
	}.NativeNodeID()
	err = g.AddNodeContext(ctx, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.ErrorIs(t, err, graph_store.ErrPersistedNodeFields)
}
