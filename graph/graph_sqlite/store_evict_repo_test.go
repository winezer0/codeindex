package graph_sqlite

import (
	"context"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"testing"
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
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "generated.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", FilePath: "generated.go", LocalName: "generated", ImportedName: "generated", ImportPath: "example/generated",
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "user.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", FilePath: "user.go", LocalName: "user", ImportedName: "user", ImportPath: "example/user",
		ResolutionSource: basetypes.ImportBindingSourceUserConfig,
	}}))
	_, err = s.db.Exec(`
		INSERT INTO file_mtimes(scope_id, repo_prefix, file_path, mtime_ns) VALUES (?, 'repo', 'file.go', 1);
		INSERT INTO constant_values(scope_id, node_id, workspace_id, repo_prefix, file_path, value) VALUES (?, 'repo:fn', ?, 'repo', 'file.go', '1');
		INSERT INTO ref_facts(scope_id, workspace_id, repo_prefix, from_id, to_id, kind, file_path) VALUES (?, ?, 'repo', 'repo:fn', 'external:fn', 'calls', 'file.go');
		        INSERT INTO churn_enrichment(node_id, scope_id, repo_prefix) VALUES ('repo:fn', ?, 'repo');
		        INSERT INTO coverage_enrichment(node_id, scope_id, repo_prefix) VALUES ('repo:fn', ?, 'repo');
		        INSERT INTO release_enrichment(node_id, scope_id, repo_prefix) VALUES ('repo:fn', ?, 'repo');
		        INSERT INTO blame_enrichment(node_id, scope_id, repo_prefix) VALUES ('repo:fn', ?, 'repo');
		INSERT INTO repo_index_state(scope_id, workspace_id, repo_prefix, project_id, analysis_contract_snapshot) VALUES (?, ?, 'repo', '.', '{}');`,
		codeScope.ScopeID, codeScope.ScopeID, codeScope.WorkspaceID, codeScope.ScopeID, codeScope.WorkspaceID, codeScope.ScopeID, codeScope.ScopeID, codeScope.ScopeID, codeScope.ScopeID, codeScope.ScopeID, codeScope.WorkspaceID)
	require.NoError(t, err)
	repository := scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix}
	nodes, edges, err := s.EvictRepoContext(context.Background(), repository)
	require.Equal(t, 2, nodes)
	require.Equal(t, 1, edges)
	require.Equal(t, 0, len(graph_testutil.NodesByRepoPrefix(t, context.Background(), s, "repo")))
	for _, table := range []string{"file_mtimes", "constant_values", "ref_facts", "churn_enrichment", "coverage_enrichment", "release_enrichment", "blame_enrichment", "repo_index_state"} {
		var count int
		require.NoError(t, s.db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE scope_id = ?", codeScope.ScopeID).Scan(&count))
		require.Zero(t, count, table)
	}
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
	newNode := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "new", FilePath: "new.go", RepoPrefix: "repo", WorkspaceID: codeScope.WorkspaceID, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	s.BeginShadowLoadForRepoContext(context.Background(), scope.RepositoryScope{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix})
	require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{newNode}, nil))
	s.AbortShadowLoadContext(context.Background())
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, oldNode.ID))
	require.Nil(t, graph_testutil.Node(t, context.Background(), s, newNode.ID))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, otherNode.ID))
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
	require.NoError(t, s.AddShadowImportBindingsContext(context.Background(), []graph_store.ImportBinding{{
		WorkspaceID: codeScope.WorkspaceID, ScopeID: codeScope.ScopeID, RepoPrefix: "repo", ProjectID: codeScope.ProjectID, FilePath: "new.go", LocalName: "lib", ImportedName: "lib", ImportPath: "example/lib",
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
