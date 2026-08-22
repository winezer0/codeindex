package indexer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graphsidecar"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

func TestReindexFilesContextPublishesSQLiteSnapshotAtomically(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package sample\nimport \"fmt\"\nfunc Main() { fmt.Println(\"ok\") }\n"), 0644))

	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	defer store.Close()
	idx, err := indexer.New(store, indexer.NewRegistry(), indexer.DefaultConfig(), zap.NewNop())
	require.NoError(t, err)
	defer idx.Close()
	_, err = idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	require.NotEmpty(t, testutil.FileNodes(t, t.Context(), store, "lib.go"))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc RunV2() {}\n"), 0644))
	_, err = idx.ReindexFilesContext(t.Context(), dir, []string{"lib.go"})
	require.NoError(t, err)
	scopes, err := store.ListScopesContext(t.Context(), scope.ScopeFilter{})
	require.NoError(t, err)
	foundMainBinding := false
	for _, codeScope := range scopes {
		bindings, readErr := store.ListImportBindingsInScopeContext(t.Context(), codeScope, "main.go")
		require.NoError(t, readErr)
		if len(bindings) > 0 {
			foundMainBinding = true
		}
	}
	require.True(t, foundMainBinding, "unchanged import bindings must survive incremental publication")
	var names []string
	for _, node := range testutil.FileNodes(t, t.Context(), store, "lib.go") {
		names = append(names, node.Name)
	}
	require.Contains(t, names, "RunV2")
	require.NotContains(t, names, "Run")
}

func TestReindexFilesContextPreservesSQLiteSidecars(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/sidecars\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package sample\nfunc Main() {}\n"), 0644))

	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	defer store.Close()
	idx, err := indexer.New(store, indexer.NewRegistry(), indexer.DefaultConfig(), zap.NewNop())
	require.NoError(t, err)
	defer idx.Close()
	_, err = idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)

	codeScopes, err := store.ListScopesContext(t.Context(), scope.ScopeFilter{})
	require.NoError(t, err)
	require.Len(t, codeScopes, 1)
	codeScope := codeScopes[0]
	mainNodes := testutil.FileNodes(t, t.Context(), store, "main.go")
	libNodes := testutil.FileNodes(t, t.Context(), store, "lib.go")
	mainID := nodeIDByName(mainNodes, "Main")
	libID := nodeIDByName(libNodes, "Run")
	require.NotEmpty(t, mainID)
	require.NotEmpty(t, libID)

	require.NoError(t, store.BulkSetChurn(codeScope.ScopeID, []graphsidecar.Churn{{NodeID: mainID, CommitCount: 7}, {NodeID: libID, CommitCount: 9}}))
	require.NoError(t, store.BulkSetCoverage(codeScope.ScopeID, []graphsidecar.Coverage{{NodeID: mainID, CoveragePct: 80}, {NodeID: libID, CoveragePct: 90}}))
	require.NoError(t, store.BulkSetReleases(codeScope.ScopeID, []graphsidecar.Release{{NodeID: mainID, AddedIn: "v1"}, {NodeID: libID, AddedIn: "v1"}}))
	require.NoError(t, store.BulkSetBlame(codeScope.ScopeID, []graphsidecar.Blame{{NodeID: mainID, Commit: "main-commit"}, {NodeID: libID, Commit: "lib-commit"}}))
	require.NoError(t, store.BulkSetConstantValuesContext(t.Context(), codeScope.ScopeID, []graph_store.ConstantValueRow{{NodeID: mainID, FilePath: "main.go", Value: "keep"}, {NodeID: libID, FilePath: "lib.go", Value: "drop"}}))
	require.NoError(t, store.BulkSetRefFactsContext(t.Context(), codeScope.ScopeID, []graph_store.RefFact{{FromID: mainID, ToID: "external:keep", Kind: "calls", FilePath: "main.go"}, {FromID: mainID, ToID: libID, Kind: "calls", FilePath: "main.go"}, {FromID: libID, ToID: "external:drop", Kind: "calls", FilePath: "lib.go"}}))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc RunV2() {}\n"), 0644))
	_, err = idx.ReindexFilesContext(t.Context(), dir, []string{"lib.go"})
	require.NoError(t, err)

	churn := store.ChurnRows(codeScope.ScopeID)
	require.Contains(t, churn, graphsidecar.Churn{NodeID: mainID, ScopeID: codeScope.ScopeID, RepoPrefix: codeScope.RepoPrefix, CommitCount: 7})
	require.NotContains(t, churn, graphsidecar.Churn{NodeID: libID, ScopeID: codeScope.ScopeID, RepoPrefix: codeScope.RepoPrefix, CommitCount: 9})
	coverage := store.CoverageRows(codeScope.ScopeID)
	require.Equal(t, 1, len(coverage))
	require.Equal(t, mainID, coverage[0].NodeID)
	require.Equal(t, 80.0, coverage[0].CoveragePct)
	releases := store.ReleaseRows(codeScope.ScopeID)
	require.Equal(t, []graphsidecar.Release{{NodeID: mainID, ScopeID: codeScope.ScopeID, RepoPrefix: codeScope.RepoPrefix, AddedIn: "v1"}}, releases)
	blame := store.BlameRows(codeScope.ScopeID)
	require.Equal(t, []graphsidecar.Blame{{NodeID: mainID, ScopeID: codeScope.ScopeID, RepoPrefix: codeScope.RepoPrefix, Commit: "main-commit"}}, blame)
	values, err := store.ConstantValuesByNodeIDsContext(t.Context(), codeScope.ScopeID, []string{mainID, libID})
	require.NoError(t, err)
	require.Equal(t, map[string]string{mainID: "keep"}, values)
	facts, err := store.LoadRefFactsByFilesContext(t.Context(), codeScope.ScopeID, nil)
	require.NoError(t, err)
	require.Len(t, facts, 1)
	require.Equal(t, mainID, facts[0].FromID)
}

func nodeIDByName(nodes []*basetypes.Node, name string) string {
	for _, node := range nodes {
		if node != nil && node.Name == name {
			return node.ID
		}
	}
	return ""
}
