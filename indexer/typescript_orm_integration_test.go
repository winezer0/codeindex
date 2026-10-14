package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeORMEntityTablePersists checks table facts after Phase 1–3 indexing.
func TestTypeORMEntityTablePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-orm", DefaultConfig())
	want := map[string]bool{"users": false, "quoted_accounts": false, "ordered_accounts": false}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeModelsTable {
			continue
		}
		name, _ := edge.Meta[basetypes.MetaTableName].(string)
		if _, ok := want[name]; !ok || want[name] {
			t.Fatalf("unexpected or duplicate table: %q", name)
		}
		want[name] = true
	}
	for name, found := range want {
		if !found {
			t.Errorf("missing table %q", name)
		}
	}
}
