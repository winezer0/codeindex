package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustAxumMethodRouteSurvivesIndexing checks persisted HTTP method evidence.
func TestRustAxumMethodRouteSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	seen := 0
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "AxumRoute.rs" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkAxum {
			continue
		}
		seen++
		if node.Name != "/items" || node.Meta[basetypes.MetaHTTPMethod] != "GET" || node.Meta[basetypes.MetaContractID] != "http::GET::/items" {
			t.Errorf("route=%+v", node)
		}
	}
	if seen != 1 {
		t.Fatalf("Axum route count=%d", seen)
	}
}
