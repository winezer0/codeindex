package graph_sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestNodeTextFilterSearchesUserVisibleFields(t *testing.T) {
	where, args := buildNodeFilter(graph_store.NodeQuery{Text: "exec.go"})
	require.Contains(t, where, "LOWER(name)")
	require.Contains(t, where, "LOWER(qual_name)")
	require.Contains(t, where, "LOWER(file_path)")
	require.Equal(t, []any{"%exec.go%", "%exec.go%", "%exec.go%", "%exec.go%"}, args)
}

func TestNodeTextSearchRanksExactNameBeforePathMatch(t *testing.T) {
	store, err := Open(t.TempDir() + "/query-ranking.sqlite")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "path", Kind: basetypes.KindFunction, Name: "Run", QualName: "pkg.Run", FilePath: "cmd/exec.go"},
		{ID: "qualified", Kind: basetypes.KindFunction, Name: "Other", QualName: "exec", FilePath: "other.go"},
		{ID: "name", Kind: basetypes.KindFunction, Name: "exec", QualName: "pkg.exec", FilePath: "main.go"},
	}, nil))

	nodes, err := store.QueryNodesContext(t.Context(), graph_store.NodeQuery{Text: "exec", Limit: 10})
	require.NoError(t, err)
	require.Equal(t, []string{"name", "qualified", "path"}, []string{nodes[0].ID, nodes[1].ID, nodes[2].ID})
}

func TestNodePackageFilterUsesPkgNameOnly(t *testing.T) {
	store, err := Open(t.TempDir() + "/package-query.sqlite")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "package", Kind: basetypes.KindFunction, PkgName: "App/Network", QualName: "unrelated.Run"},
		{ID: "qual-name", Kind: basetypes.KindFunction, PkgName: "vendor/other", QualName: "app/http.Run"},
	}, nil))

	nodes, err := store.QueryNodesContext(t.Context(), graph_store.NodeQuery{Packages: []string{"  app/  "}})
	require.NoError(t, err)
	require.Len(t, nodes, 1)
	require.Equal(t, []string{"package"}, []string{nodes[0].ID})
	nodes, err = store.QueryNodesContext(t.Context(), graph_store.NodeQuery{Packages: []string{"app/http"}})
	require.NoError(t, err)
	require.Empty(t, nodes)

	nodes, err = store.QueryNodesContext(t.Context(), graph_store.NodeQuery{Packages: []string{"  "}})
	require.NoError(t, err)
	require.Len(t, nodes, 2)
}

func TestEdgePackageFilterUsesPkgNameAndAllowsMissingTarget(t *testing.T) {
	store, err := Open(t.TempDir() + "/package-edge-query.sqlite")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "from", Kind: basetypes.KindFunction, PkgName: "APP/http", QualName: "unrelated.Source"},
		{ID: "matching-to", Kind: basetypes.KindFunction, PkgName: "app/exec"},
		{ID: "qual-to", Kind: basetypes.KindFunction, PkgName: "vendor/other", QualName: "app/exec.Sink"},
	}, []*basetypes.Edge{
		{From: "from", To: "matching-to", Kind: basetypes.EdgeValueFlow},
		{From: "from", To: "qual-to", Kind: basetypes.EdgeValueFlow},
		{From: "from", To: "missing-target", Kind: basetypes.EdgeValueFlow},
	}))

	edges, err := store.QueryEdgesContext(t.Context(), graph_store.EdgeQuery{Packages: []string{" app/ "}})
	require.NoError(t, err)
	require.Len(t, edges, 2)
	require.Equal(t, []string{"matching-to", "missing-target"}, []string{edges[0].To, edges[1].To})
}

// TestFilePathQueryUsesIndex verifies structured file filtering remains indexable.
func TestFilePathQueryUsesIndex(t *testing.T) {
	store, err := Open(t.TempDir() + "/query-plan.sqlite")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	where, args := buildNodeFilter(graph_store.NodeQuery{FilePaths: []string{"src/main.go"}})
	rows, err := store.db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN SELECT id FROM nodes WHERE "+where, args...)
	require.NoError(t, err)
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		plan.WriteString(detail)
	}
	require.NoError(t, rows.Err())
	require.Contains(t, plan.String(), "nodes_by_file")
}

// TestUnitIDQueryUsesIndex verifies scoped unit lookups use the code-unit index.
func TestUnitIDQueryUsesIndex(t *testing.T) {
	store, err := Open(t.TempDir() + "/unit-query-plan.sqlite")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	where, args := buildNodeFilter(graph_store.NodeQuery{ScopeIDs: []string{"scope"}, ProjectIDs: []string{"project"}, UnitIDs: []string{"unit"}})
	rows, err := store.db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN SELECT id FROM nodes WHERE "+where, args...)
	require.NoError(t, err)
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		plan.WriteString(detail)
	}
	require.NoError(t, rows.Err())
	require.Contains(t, plan.String(), "nodes_by_scope_unit")
}
