package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestNodeWriteRegistersScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	scopeID, err := scope.BuildScopeID("ws", "repo", "services/api")
	require.NoError(t, err)
	value := scope.CodeScope{ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "services/api", IdentityVersion: scope.IdentityVersion}
	ctx := context.Background()
	require.NoError(t, s.AddNodeContext(ctx, &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Name: "Run", ScopeID: value.ScopeID, WorkspaceID: value.WorkspaceID, RepoPrefix: value.RepoPrefix, ProjectID: value.ProjectID}))
	got, found, err := s.GetScopeContext(ctx, value.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, value, got)
}

func TestValidateScopeIntegrityRejectsMissingNodeScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, &basetypes.Node{
		ID: "node", Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	}))
	_, err = s.db.ExecContext(ctx, `DELETE FROM code_scopes WHERE scope_id = ?`, scopeID)
	require.NoError(t, err)
	require.ErrorContains(t, s.ValidateScopeIntegrityContext(ctx), `scope "`+scopeID+`" is not registered`)
}

func TestNodeWriteRejectsUnscopedAfterScopedWrite(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, &basetypes.Node{
		ID: "scoped", Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	}))

	err = s.AddNodeContext(ctx, &basetypes.Node{ID: "unscoped", Kind: basetypes.KindFunction, WorkspaceID: "ws"})
	require.ErrorContains(t, err, "scope ID is required")
}

func TestNodeWriteRejectsMismatchedCanonicalScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	id := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: "other-scope", IsResolved: true,
	}.ToNodeID()

	err = s.AddNodeContext(ctx, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.ErrorIs(t, err, graph_store.ErrNodeIdentityScope)
}
