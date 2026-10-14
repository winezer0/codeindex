package indexer_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestGoConstantAliasesKeepLexicalValuesAfterIndexing checks persisted aliases.
func TestGoConstantAliasesKeepLexicalValuesAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	scopes, err := graph.ListScopesContext(t.Context(), scope.ScopeFilter{})
	if err != nil || len(scopes) != 1 {
		t.Fatalf("scopes=%v, err=%v", scopes, err)
	}
	ids := map[int]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "ConstScope.go" && node.Kind == basetypes.KindConstant && node.Name == "Alias" {
			ids[node.StartLine] = node.ID
		}
	}
	if ids[6] == "" || ids[12] == "" {
		t.Fatalf("alias IDs=%v", ids)
	}
	values, err := graph.ConstantValuesByNodeIDsContext(t.Context(), scopes[0].ScopeID, []string{ids[6], ids[12]})
	if err != nil {
		t.Fatal(err)
	}
	if values[ids[6]] != "GLOBAL" || values[ids[12]] != "LOCAL" {
		t.Fatalf("alias values=%v", values)
	}
}

// TestGoConstantAliasesPersistInSQLite checks the durable constant sidecar.
func TestGoConstantAliasesPersistInSQLite(t *testing.T) {
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	idx, err := indexer.New(store, indexer.NewRegistry(), DefaultConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("fixture path unavailable")
	}
	root := filepath.Join(filepath.Dir(source), "..", "..", "vulndemo", "others", "go-flow")
	if _, err := idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	scopes, err := store.ListScopesContext(t.Context(), scope.ScopeFilter{})
	if err != nil || len(scopes) != 1 {
		t.Fatalf("scopes=%v, err=%v", scopes, err)
	}
	ids := map[int]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), store) {
		if filepath.Base(node.FilePath) == "ConstScope.go" && node.Kind == basetypes.KindConstant && node.Name == "Alias" {
			ids[node.StartLine] = node.ID
		}
	}
	values, err := store.ConstantValuesByNodeIDsContext(t.Context(), scopes[0].ScopeID, []string{ids[6], ids[12]})
	if err != nil || values[ids[6]] != "GLOBAL" || values[ids[12]] != "LOCAL" {
		t.Fatalf("alias values=%v, err=%v", values, err)
	}
}
