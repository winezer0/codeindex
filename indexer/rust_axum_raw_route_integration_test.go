package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustAxumRawRouteSurvivesIndexing checks literal and dynamic path evidence.
func TestRustAxumRawRouteSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	seen := false
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "AxumRawRoute.rs" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkAxum {
			continue
		}
		if node.Name != "/raw/items" || node.Meta[basetypes.MetaHTTPMethod] != "GET" || node.Meta[basetypes.MetaContractID] != "http::GET::/raw/items" {
			t.Errorf("route=%+v", node)
		}
		seen = true
	}
	if !seen {
		t.Fatal("missing raw route")
	}
}
