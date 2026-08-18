package graph_sqlite

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestEvictRepoRemovesGeneratedSidecarsAndKeepsUserBindings(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()

	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo:file", Kind: basetypes.KindFile, Name: "file.go", FilePath: "file.go", RepoPrefix: "repo"})
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo:fn", Kind: basetypes.KindFunction, Name: "run", FilePath: "file.go", RepoPrefix: "repo"})
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "external:fn", Kind: basetypes.KindFunction, Name: "external", FilePath: "external.go", RepoPrefix: "other"})
	s.AddEdgeContext(context.Background(), &basetypes.Edge{From: "repo:fn", To: "external:fn", Kind: basetypes.EdgeCalls, SourceFile: "file.go"})

	require.NoError(t, s.ReplaceImportBindingsContext(context.Background(), "repo", "generated.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", FilePath: "generated.go", LocalName: "generated", ImportPath: "example/generated",
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	require.NoError(t, s.ReplaceImportBindingsContext(context.Background(), "repo", "user.go", []graph_store.ImportBinding{{
		RepoPrefix: "repo", FilePath: "user.go", LocalName: "user", ImportPath: "example/user",
		ResolutionSource: basetypes.ImportBindingSourceUserConfig,
	}}))

	_, err = s.db.Exec(`
		INSERT INTO file_mtimes(repo_prefix, file_path, mtime_ns) VALUES ('repo', 'file.go', 1);
		INSERT INTO constant_values(node_id, repo_prefix, file_path, value) VALUES ('repo:fn', 'repo', 'file.go', '1');
		INSERT INTO ref_facts(repo_prefix, from_id, to_id, kind, file_path) VALUES ('repo', 'repo:fn', 'external:fn', 'calls', 'file.go');
		INSERT INTO churn_enrichment(node_id, repo_prefix) VALUES ('repo:fn', 'repo');
		INSERT INTO coverage_enrichment(node_id, repo_prefix) VALUES ('repo:fn', 'repo');
		INSERT INTO release_enrichment(node_id, repo_prefix) VALUES ('repo:fn', 'repo');
		INSERT INTO blame_enrichment(node_id, repo_prefix) VALUES ('repo:fn', 'repo');
		INSERT INTO repo_index_state(repo_prefix, extractor_versions) VALUES ('repo', '{}');`)
	require.NoError(t, err)

	nodes, edges, err := s.EvictRepoContext(context.Background(), "repo")
	require.Equal(t, 2, nodes)
	require.Equal(t, 1, edges)
	require.Equal(t, 0, len(graph_testutil.RepoNodes(t, context.Background(), s, "repo")))

	for _, table := range []string{"file_mtimes", "constant_values", "ref_facts", "churn_enrichment", "coverage_enrichment", "release_enrichment", "blame_enrichment", "repo_index_state"} {
		var count int
		require.NoError(t, s.db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE repo_prefix = 'repo'").Scan(&count))
		require.Zero(t, count, table)
	}
	var userCount int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM import_bindings WHERE repo_prefix = 'repo' AND resolution_source = ?`, basetypes.ImportBindingSourceUserConfig).Scan(&userCount))
	require.Equal(t, 1, userCount)
}

func TestScopedShadowLoadRollsBackRepositoryOnAbort(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()

	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "old", Kind: basetypes.KindFunction, Name: "old", FilePath: "old.go", RepoPrefix: "repo"})
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "other", Kind: basetypes.KindFunction, Name: "other", FilePath: "other.go", RepoPrefix: "other"})

	s.BeginShadowLoadForRepoContext(context.Background(), "repo")
	require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{{ID: "new", Kind: basetypes.KindFunction, Name: "new", FilePath: "new.go", RepoPrefix: "repo"}}, nil))
	s.AbortShadowLoadContext(context.Background())

	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, "old"))
	require.Nil(t, graph_testutil.Node(t, context.Background(), s, "new"))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, "other"))
}

func TestScopedShadowLoadCommitsGraphAndBindingsTogether(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()

	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "old", Kind: basetypes.KindFunction, Name: "old", FilePath: "old.go", RepoPrefix: "repo"})
	s.BeginShadowLoadForRepoContext(context.Background(), "repo")
	require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{{ID: "new", Kind: basetypes.KindFunction, Name: "new", FilePath: "new.go", RepoPrefix: "repo"}}, nil))
	require.NoError(t, s.AddShadowImportBindingsContext(context.Background(), []graph_store.ImportBinding{{
		RepoPrefix: "repo", FilePath: "new.go", LocalName: "lib", ImportPath: "example/lib",
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}}))
	require.NoError(t, s.AddShadowMetadataContext(context.Background(), map[string]int64{"new.go": 7}, graph_store.RepoIndexState{
		RepoPrefix: "repo", ExtractorVersions: `{"__codeindex_context_contract":2}`,
	}))
	require.NoError(t, s.FinishShadowLoadContext(context.Background()))

	require.Nil(t, graph_testutil.Node(t, context.Background(), s, "old"))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), s, "new"))
	bindings, err := s.ListImportBindingsContext(context.Background(), "repo", "", "new.go")
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	var mtime int64
	require.NoError(t, s.db.QueryRow(`SELECT mtime_ns FROM file_mtimes WHERE repo_prefix = 'repo' AND file_path = 'new.go'`).Scan(&mtime))
	require.Equal(t, int64(7), mtime)
	_, found, err := s.GetRepoIndexStateContext(context.Background(), "repo")
	require.NoError(t, err)
	require.True(t, found)
}
