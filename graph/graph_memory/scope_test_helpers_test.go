package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func registerMemoryTestScope(t *testing.T, g *Graph, label string) string {
	t.Helper()
	repository := memoryTestRepositoryScope(label)
	id, err := scope.BuildScopeID(repository.WorkspaceID, repository.RepositoryID, ".")
	require.NoError(t, err)
	require.NoError(t, g.RegisterScopeContext(context.Background(), scope.CodeScope{ScopeID: id, WorkspaceID: repository.WorkspaceID, RepositoryID: repository.RepositoryID, RepoPrefix: label, ProjectID: "."}))
	return id
}

func memoryTestRepositoryScope(label string) scope.RepositoryScope {
	return scope.RepositoryScope{WorkspaceID: "workspace-" + label, RepositoryID: "repository-" + label, RepoPrefix: label}
}

func stampMemoryTestNode(node *basetypes.Node, label string) *basetypes.Node {
	repository := memoryTestRepositoryScope(label)
	node.WorkspaceID = repository.WorkspaceID
	node.RepositoryID = repository.RepositoryID
	node.RepoPrefix = repository.RepoPrefix
	node.ProjectID = "."
	var err error
	node.ScopeID, err = scope.BuildScopeID(repository.WorkspaceID, repository.RepositoryID, node.ProjectID)
	if err != nil {
		panic(err)
	}
	return node
}
