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
	id, err := scope.BuildScopeID(repository.WorkspaceID, repository.RepoPrefix, ".")
	require.NoError(t, err)
	require.NoError(t, g.RegisterScopeContext(context.Background(), scope.CodeScope{ScopeID: id, WorkspaceID: repository.WorkspaceID, RepoPrefix: label, ProjectID: "."}))
	return id
}

func memoryTestRepositoryScope(label string) scope.RepositoryScope {
	return scope.RepositoryScope{WorkspaceID: "workspace-" + label, RepoPrefix: label}
}

func canonicalMemoryTestNode(node *basetypes.Node) *basetypes.Node {
	node.ID = basetypes.ToNode{
		NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath,
		StartLine: node.StartLine, StartCol: node.StartCol,
		PkgName: node.PkgName, TypeName: node.TypeName, QualName: node.QualName,
		Language: node.Language, Ecosys: node.Ecosys, ScopeID: node.ScopeID,
		ArgCount: node.ArgCount, IsResolved: true,
	}.ToNodeID()
	return node
}

func stampMemoryTestNode(node *basetypes.Node, label string) *basetypes.Node {
	repository := memoryTestRepositoryScope(label)
	node.WorkspaceID = repository.WorkspaceID
	node.RepoPrefix = repository.RepoPrefix
	node.ProjectID = "."
	return node
}
