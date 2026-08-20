package graph_sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/scope"
)

func registerSQLiteTestScope(t *testing.T, store *graph_sqlite.Store, label string) scope.CodeScope {
	t.Helper()
	workspaceID := "workspace-" + label
	repositoryID := "repository-" + label
	scopeID, err := scope.BuildScopeID(workspaceID, repositoryID, ".")
	require.NoError(t, err)
	value := scope.CodeScope{ScopeID: scopeID, WorkspaceID: workspaceID, RepositoryID: repositoryID, RepoPrefix: label, ProjectID: "."}
	require.NoError(t, store.RegisterScopeContext(context.Background(), value))
	return value
}
