package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestEvictRepoRemovesGeneratedSidecarsAndKeepsUserBindings(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	repoFile := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFile, Name: "file.go", FilePath: "file.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	repoFn := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "run", FilePath: "file.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	require.NoError(t, s.AddNodeContext(context.Background(), repoFile))
	require.NoError(t, s.AddNodeContext(context.Background(), repoFn))
	otherScope := testEvictScope("other")
	externalFn := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "external", FilePath: "external.go", RepoPrefix: "other", WorkspaceID: otherScope.WorkspaceID, ProjectID: otherScope.ProjectID, ScopeID: otherScope.ScopeID})
	require.NoError(t, s.AddNodeContext(context.Background(), externalFn))
	require.NoError(t, s.AddEdgeContext(context.Background(), &basetypes.Edge{From: repoFn.ID, To: externalFn.ID, Kind: basetypes.EdgeCalls, SourceFile: "file.go"}))
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "generated.go", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		RepoPrefix: "repo", FilePath: "generated.go", Language: basetypes.LanguageGo, LocalName: "generated", ImportedName: "generated", ImportPath: "example/generated",
		ImportSiteID:     basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "generated.go", 0, 0),
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "user.go", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		RepoPrefix: "repo", FilePath: "user.go", Language: basetypes.LanguageGo, LocalName: "user", ImportedName: "user", ImportPath: "example/user",
		ImportSiteID:     basetypes.BuildImportSiteID(basetypes.ImportBindingSourceUserConfig, "user.go", 0, 0),
		ResolutionSource: basetypes.ImportBindingSourceUserConfig,
	}}))
	_, err = s.db.Exec(`
		INSERT INTO file_mtimes(scope_id, repo_prefix, file_path, mtime_ns) VALUES (?, 'repo', 'file.go', 1);
		INSERT INTO constant_values(scope_id, node_id, file_path, value) VALUES (?, 'repo:fn', 'file.go', '1');`,
		codeScope.ScopeID, codeScope.ScopeID)
	require.NoError(t, err)
	require.NoError(t, s.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
	}))
	repository := scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix}
	nodes, edges, err := s.EvictRepoContext(context.Background(), repository)
	require.Equal(t, 2, nodes)
	require.Equal(t, 1, edges)
	require.Equal(t, 0, len(graph_testutil.NodesByRepoPrefix(t, context.Background(), s, "repo")))
	for _, table := range []string{"file_mtimes", "constant_values"} {
		var count int
		require.NoError(t, s.db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE scope_id = ?", codeScope.ScopeID).Scan(&count))
		require.Zero(t, count, table)
	}
	_, found, err := s.GetRepoIndexStateContext(context.Background(), codeScope.ScopeID)
	require.NoError(t, err)
	require.False(t, found)
	keptScope, found, err := s.GetScopeContext(context.Background(), codeScope.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, codeScope.ScopeID, keptScope.ScopeID)
	var userCount int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM import_bindings WHERE repo_prefix = 'repo' AND resolution_source = ?`, basetypes.ImportBindingSourceUserConfig).Scan(&userCount))
	require.Equal(t, 1, userCount)
}
func TestEvictRepoUsesStableRepositoryIdentity(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	scopeA := testEvictScope("repo-a")
	scopeB := testEvictScope("repo-b")
	require.NoError(t, s.RegisterScopeContext(ctx, scopeA))
	require.NoError(t, s.RegisterScopeContext(ctx, scopeB))
	aNode := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFile, Name: "a.go", FilePath: "a.go",
		WorkspaceID: scopeA.WorkspaceID,
		RepoPrefix:  scopeA.RepoPrefix, ProjectID: scopeA.ProjectID, ScopeID: scopeA.ScopeID,
	})
	bNode := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFile, Name: "b.go", FilePath: "b.go",
		WorkspaceID: scopeB.WorkspaceID,
		RepoPrefix:  scopeB.RepoPrefix, ProjectID: scopeB.ProjectID, ScopeID: scopeB.ScopeID,
	})
	require.NoError(t, s.AddNodeContext(ctx, aNode))
	require.NoError(t, s.AddNodeContext(ctx, bNode))
	nodes, edges, err := s.EvictRepoContext(ctx, scope.RepositoryScope{
		WorkspaceID: scopeA.WorkspaceID,
		RepoPrefix:  scopeA.RepoPrefix,
	})
	require.NoError(t, err)
	require.Equal(t, 1, nodes)
	require.Equal(t, 0, edges)
	removed, err := s.GetNodeContext(ctx, aNode.ID)
	require.NoError(t, err)
	require.Nil(t, removed)
	remaining, err := s.GetNodeContext(ctx, bNode.ID)
	require.NoError(t, err)
	require.NotNil(t, remaining)
}
func TestScopedShadowLoadRollsBackRepositoryOnAbort(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	otherScope := testEvictScope("other")
	oldNode := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "old", FilePath: "old.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	otherNode := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "other", FilePath: "other.go", RepoPrefix: "other", WorkspaceID: otherScope.WorkspaceID, ProjectID: otherScope.ProjectID, ScopeID: otherScope.ScopeID})
	require.NoError(t, s.AddNodeContext(context.Background(), oldNode))
	require.NoError(t, s.AddNodeContext(context.Background(), otherNode))
	oldState := graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, IndexedSHA: "old"}
	require.NoError(t, s.SetRepoIndexStateContext(context.Background(), oldState))
	newNode := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "new", FilePath: "new.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	s.BeginShadowLoadForRepoContext(context.Background(), scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix})
	require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{newNode}, nil))
	newState := oldState
	newState.IndexedSHA = "new"
	require.NoError(t, s.AddShadowMetadataContext(context.Background(), nil, newState))
	s.AbortShadowLoadContext(context.Background())
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, oldNode.ID))
	require.Nil(t, graph_testutil.Node(t, context.Background(), s, newNode.ID))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, otherNode.ID))
	got, found, err := s.GetRepoIndexStateContext(context.Background(), codeScope.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, oldState, got)
}
func TestScopedShadowLoadCommitsGraphAndBindingsTogether(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	oldNode := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "old", FilePath: "old.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	require.NoError(t, s.AddNodeContext(context.Background(), oldNode))
	newNode := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "new", FilePath: "new.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	s.BeginShadowLoadForRepoContext(context.Background(), scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix})
	require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{newNode}, nil))
	require.NoError(t, s.AddShadowImportBindingsContext(context.Background(), []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		WorkspaceID: codeScope.WorkspaceID, ScopeID: codeScope.ScopeID, RepoPrefix: "repo", ProjectID: codeScope.ProjectID, FilePath: "new.go", Language: basetypes.LanguageGo, LocalName: "lib", ImportedName: "lib", ImportPath: "example/lib",
		ImportSiteID:     basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "new.go", 0, 0),
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	require.NoError(t, s.AddShadowMetadataContext(context.Background(), map[string]int64{"new.go": 7}, graph_store.RepoIndexState{
		ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: `{"__codeindex_context_contract":2}`,
	}))
	require.NoError(t, s.FinishShadowLoadContext(context.Background()))
	require.Nil(t, graph_testutil.Node(t, context.Background(), s, oldNode.ID))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, newNode.ID))
	bindings, err := s.ListImportBindingsInScopeContext(context.Background(), codeScope, "new.go")
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	var mtime int64
	require.NoError(t, s.db.QueryRow(`SELECT mtime_ns FROM file_mtimes WHERE scope_id = ? AND file_path = 'new.go'`, codeScope.ScopeID).Scan(&mtime))
	require.Equal(t, int64(7), mtime)
	_, found, err := s.GetRepoIndexStateContext(context.Background(), codeScope.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
}

// TestShadowMetadataUsesPersistedRepositoryCounts verifies metadata counts after SQLite deduplication.
func TestShadowMetadataUsesPersistedRepositoryCounts(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	from := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "from", FilePath: "main.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: ".", ScopeID: codeScope.ScopeID})
	to := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "to", FilePath: "main.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: ".", ScopeID: codeScope.ScopeID})
	ctx := context.Background()
	require.NoError(t, s.BeginShadowLoadForRepoContext(ctx, scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix}))
	require.NoError(t, s.AddShadowBatchContext(ctx, []*basetypes.Node{from, to}, []*basetypes.Edge{{From: from.ID, To: to.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1}}))
	require.NoError(t, s.AddShadowMetadataContext(ctx, nil, graph_store.RepoIndexState{
		ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: ".", NodeCount: 999, EdgeCount: 999,
	}))
	require.NoError(t, s.FinishShadowLoadContext(ctx))
	state, found, err := s.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, 2, state.NodeCount)
	require.Equal(t, 1, state.EdgeCount)
}

func testEvictScope(repoPrefix string) scope.CodeScope {
	workspaceID := "workspace"
	scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, ".")
	if err != nil {
		panic(err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: ".", ScopeID: scopeID}
}
