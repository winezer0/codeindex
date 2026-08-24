package graph_sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func canonicalSQLiteExternalTestNode(node *basetypes.Node) *basetypes.Node {
	node.ID = basetypes.ToNode{
		NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath,
		StartLine: node.StartLine, StartCol: node.StartCol,
		PkgName: node.PkgName, TypeName: node.TypeName, QualName: node.QualName,
		Language: node.Language, Ecosys: node.Ecosys, ScopeID: node.ScopeID,
		ArgCount: node.ArgCount, IsResolved: true,
	}.ToNodeID()
	return node
}

func registerSQLiteTestScope(t *testing.T, store *graph_sqlite.Store, label string) scope.CodeScope {
	t.Helper()
	workspaceID := "workspace-" + label
	scopeID, err := scope.BuildScopeID(workspaceID, label, ".")
	require.NoError(t, err)
	value := scope.CodeScope{ScopeID: scopeID, WorkspaceID: workspaceID, RepoPrefix: label, ProjectID: "."}
	require.NoError(t, store.RegisterScopeContext(context.Background(), value))
	return value
}
