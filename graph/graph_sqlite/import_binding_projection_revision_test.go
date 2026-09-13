package graph_sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestProjectionRevisionTracksImportBindingChanges(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	codeScope := registerSQLiteTestScope(t, store, "revision")
	binding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed,
		WorkspaceID: codeScope.WorkspaceID, ScopeID: codeScope.ScopeID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "example/pkg", LocalName: "pkg", ImportedName: "Run",
	}
	before, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	bindings := completeTestImportBindings([]graph_store.ImportBinding{binding})
	binding = bindings[0]
	require.NoError(t, store.ReplaceImportBindingsInScopeContext(ctx, codeScope, "main.go", bindings))
	afterReplace, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterReplace, before)
	require.NoError(t, store.UpsertImportBindingsInScopeContext(ctx, []graph_store.ImportBinding{binding}))
	afterUpsert, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterUpsert, afterReplace)
	require.NoError(t, store.DeleteImportBindingsInScopeContext(ctx, codeScope, "main.go"))
	afterDelete, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterDelete, afterUpsert)
}
