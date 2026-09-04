package graphquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestSeedResolverUsesSQLiteImportBindings(t *testing.T) {
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	caller := canonicalSeedNode(&basetypes.Node{
		ID: "handler", Kind: basetypes.KindFunction, Name: "Handler", FilePath: `pkg\handler.go`,
		WorkspaceID: seedScope().WorkspaceID, RepoPrefix: "repo", ProjectID: "app", ScopeID: seedScope().ScopeID, Language: basetypes.LanguageGo,
	})
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	store.AddNodeContext(context.Background(), caller)
	store.AddNodeContext(context.Background(), method)
	require.NoError(t, store.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		RepoPrefix: "repo", ProjectID: "app", FilePath: "pkg/handler.go", ImportPath: "database/sql", LocalName: "db", ImportedName: "db",
	}}))
	candidates, err := NewSeedResolver(store).Resolve(context.Background(), SeedQuery{
		Text: "db.QueryContext", ContextNodeID: caller.ID, FilePath: "pkg/handler.go",
	}, SeedResolvePolicy{AllowFuzzy: true})
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, method.ID, candidates[0].Node.ID)
}
