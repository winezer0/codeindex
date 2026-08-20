package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestEvictRepoUsesStableRepositoryIdentity(t *testing.T) {
	ctx := context.Background()
	g := New()
	scopeA := collisionRepositoryScope("repository-a")
	scopeB := collisionRepositoryScope("repository-b")
	require.NoError(t, g.RegisterScopeContext(ctx, scopeA))
	require.NoError(t, g.RegisterScopeContext(ctx, scopeB))

	require.NoError(t, g.AddNodeContext(ctx, &basetypes.Node{
		ID: "a:file", Kind: basetypes.KindFile, Name: "a.go", FilePath: "a.go",
		WorkspaceID: scopeA.WorkspaceID, RepositoryID: scopeA.RepositoryID,
		RepoPrefix: scopeA.RepoPrefix, ProjectID: scopeA.ProjectID, ScopeID: scopeA.ScopeID,
	}))
	require.NoError(t, g.AddNodeContext(ctx, &basetypes.Node{
		ID: "b:file", Kind: basetypes.KindFile, Name: "b.go", FilePath: "b.go",
		WorkspaceID: scopeB.WorkspaceID, RepositoryID: scopeB.RepositoryID,
		RepoPrefix: scopeB.RepoPrefix, ProjectID: scopeB.ProjectID, ScopeID: scopeB.ScopeID,
	}))

	nodes, edges, err := g.EvictRepoContext(ctx, scope.RepositoryScope{
		WorkspaceID:  scopeA.WorkspaceID,
		RepositoryID: scopeA.RepositoryID,
		RepoPrefix:   scopeA.RepoPrefix,
	})
	require.NoError(t, err)
	require.Equal(t, 1, nodes)
	require.Equal(t, 0, edges)

	removed, err := g.GetNodeContext(ctx, "a:file")
	require.NoError(t, err)
	require.Nil(t, removed)
	remaining, err := g.GetNodeContext(ctx, "b:file")
	require.NoError(t, err)
	require.NotNil(t, remaining)
}

func collisionRepositoryScope(repositoryID string) scope.CodeScope {
	scopeID, err := scope.BuildScopeID("workspace", repositoryID, ".")
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{
		WorkspaceID:  "workspace",
		RepositoryID: repositoryID,
		RepoPrefix:   "same",
		ProjectID:    ".",
		ScopeID:      scopeID,
	}
}
