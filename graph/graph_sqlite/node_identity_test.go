package graph_sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeStructuredFieldsRoundTrip verifies complete persistence and retrieval of node structured fields.
func TestNodeStructuredFieldsRoundTrip(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	argCount := basetypes.ExactArity(0)
	node := &basetypes.Node{
		ID: "node", Kind: basetypes.KindFunction, Name: "run", QualName: "pkg.run",
		FilePath: "pkg/run.go", StartLine: 3, StartCol: 4, EndLine: 8, EndCol: 9,
		Language: basetypes.LanguageGo, Ecosys: "go", RepoPrefix: "repo", WorkspaceID: "workspace",
		ProjectID: "project", ArgCount: &argCount,
	}
	store.AddNodeContext(context.Background(), node)

	got := graph_testutil.Node(t, context.Background(), store, node.ID)
	require.NotNil(t, got)
	require.Equal(t, node.StartCol, got.StartCol)
	require.Equal(t, node.EndCol, got.EndCol)
	require.Equal(t, node.ProjectID, got.ProjectID)
	require.Equal(t, node.Ecosys, got.Ecosys)
	require.NotNil(t, got.ArgCount)
	require.True(t, got.ArgCount.Contains(0))
}

// TestEdgeArgCountRoundTrip verifies that call arity ranges survive SQLite persistence.
func TestEdgeArgCountRoundTrip(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	argCount, err := basetypes.ParseArityRange("1..*")
	require.NoError(t, err)
	require.NoError(t, store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: "caller", To: "callee", Kind: basetypes.EdgeCalls, ArgCount: &argCount,
	}))
	otherArgCount, err := basetypes.ParseArityRange("1..2")
	require.NoError(t, err)
	require.NoError(t, store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: "caller", To: "callee", Kind: basetypes.EdgeCalls, ArgCount: &otherArgCount,
	}))
	edges := graph_testutil.OutEdges(t, context.Background(), store, "caller")
	require.Len(t, edges, 2)
	seen := map[string]bool{}
	for _, edge := range edges {
		require.NotNil(t, edge.ArgCount)
		seen[edge.ArgCount.String()] = true
	}
	require.True(t, seen["1..*"])
	require.True(t, seen["1..2"])
}

// TestScopedQualNameIndexMigration verifies that the old global unique index migrates when the database is opened.
func TestScopedQualNameIndexMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.sqlite")
	database, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	_, err = database.Exec(`CREATE TABLE nodes (
		id TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, qual_name TEXT NOT NULL DEFAULT '',
		file_path TEXT NOT NULL, start_line INTEGER NOT NULL DEFAULT 0, end_line INTEGER NOT NULL DEFAULT 0,
		language TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', repo_prefix TEXT NOT NULL DEFAULT '',
		pkg_name TEXT NOT NULL DEFAULT '', workspace_id TEXT NOT NULL DEFAULT '', type_name TEXT NOT NULL DEFAULT '',
		signature TEXT, visibility TEXT, doc TEXT, meta BLOB
	) WITHOUT ROWID;
	CREATE UNIQUE INDEX nodes_by_qual ON nodes(qual_name) WHERE qual_name <> '';`)
	require.NoError(t, err)
	require.NoError(t, database.Close())

	store, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "run", QualName: "pkg.run", FilePath: "a.go", Language: basetypes.LanguageGo, RepoPrefix: "a"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "b", Kind: basetypes.KindFunction, Name: "run", QualName: "pkg.run", FilePath: "b.go", Language: basetypes.LanguageGo, RepoPrefix: "b"})
	require.Equal(t, 2, graph_testutil.NodeCount(t, context.Background(), store))
}

// TestScopedQualNameAllowsIndependentRepositories verifies that QualName uniqueness is scoped by workspace and repository.
func TestScopedQualNameAllowsIndependentRepositories(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	first := &basetypes.Node{ID: "repo-a", Kind: basetypes.KindFunction, Name: "run", QualName: "pkg.run", FilePath: "a.go", Language: basetypes.LanguageGo, WorkspaceID: "ws", RepoPrefix: "a"}
	second := &basetypes.Node{ID: "repo-b", Kind: basetypes.KindFunction, Name: "run", QualName: "pkg.run", FilePath: "b.go", Language: basetypes.LanguageGo, WorkspaceID: "ws", RepoPrefix: "b"}
	store.AddNodeContext(context.Background(), first)
	store.AddNodeContext(context.Background(), second)
	require.Equal(t, 2, graph_testutil.NodeCount(t, context.Background(), store))
}

// TestScopedQualNameAllowsDuplicateSymbols preserves distinct nodes sharing a local QualName.
func TestScopedQualNameAllowsDuplicateSymbols(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	first := &basetypes.Node{
		ID: "local-a", Kind: basetypes.KindLocal, Name: "value", QualName: "pkg.value",
		FilePath: "a.go", Language: basetypes.LanguageGo, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "project",
	}
	second := &basetypes.Node{
		ID: "local-b", Kind: basetypes.KindLocal, Name: "value", QualName: "pkg.value",
		FilePath: "b.go", Language: basetypes.LanguageGo, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "project",
	}
	store.AddBatchContext(context.Background(), []*basetypes.Node{first, second}, nil)
	require.Equal(t, 2, graph_testutil.NodeCount(t, context.Background(), store))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), store, first.ID))
	require.NotNil(t, graph_testutil.Node(t, context.Background(), store, second.ID))
}
