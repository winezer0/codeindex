package graph_sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestInvalidateFilesIsAtomicAcrossGraphAndFreshnessRows(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	codeScope := registerSQLiteTestScope(t, store, "invalidate")
	first := canonicalSQLiteExternalTestNode(&basetypes.Node{Name: "A", Kind: basetypes.KindFunction, FilePath: "a.go", WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	second := canonicalSQLiteExternalTestNode(&basetypes.Node{Name: "B", Kind: basetypes.KindFunction, FilePath: "b.go", WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{first, second}, []*basetypes.Edge{{From: first.ID, To: second.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go"}}))
	if err := store.ReplaceImportBindingsInScopeContext(ctx, codeScope, "a.go", []graph_store.ImportBinding{
		{BindingKind: basetypes.ImportBindingKindNamed, FilePath: "a.go", Language: basetypes.LanguageGo, ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "a.go", 0, 0), ImportPath: "generated/pkg", LocalName: "generated", ImportedName: "Run", BindingOrdinal: 0, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic},
		{BindingKind: basetypes.ImportBindingKindNamed, FilePath: "a.go", Language: basetypes.LanguageGo, ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceUserConfig, "a.go", 0, 0), ImportPath: "configured/pkg", LocalName: "configured", ImportedName: "Run", BindingOrdinal: 1, ResolutionSource: basetypes.ImportBindingSourceUserConfig},
	}); err != nil {
		t.Fatal(err)
	}
	require.NoError(t, store.ReplaceFileMtimesContext(ctx, codeScope.ScopeID, map[string]int64{"a.go": 1, "b.go": 2}))
	require.NoError(t, store.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, IndexedAt: 1}))
	before, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	var writer graph_store.FileInvalidationWriter = store
	nodes, edges, err := writer.InvalidateFilesContext(ctx, codeScope, []string{"b.go", "a.go", "a.go"})
	require.NoError(t, err)
	require.Equal(t, 2, nodes)
	require.Equal(t, 1, edges)
	after, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Equal(t, before+1, after)
	bindings, err := store.ListImportBindingsInScopeContext(ctx, codeScope, "a.go")
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	require.Equal(t, basetypes.ImportBindingSourceUserConfig, bindings[0].ResolutionSource)
	mtimes, err := store.FileMtimesContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.Empty(t, mtimes)
	_, ok, err := store.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.False(t, ok)
	keptScope, found, err := store.GetScopeContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, codeScope.ScopeID, keptScope.ScopeID)
	require.NoError(t, store.ValidateScopeIntegrityContext(ctx))
}
