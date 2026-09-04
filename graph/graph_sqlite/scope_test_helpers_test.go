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
	if node != nil {
		node.InitNodeID()
	}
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
