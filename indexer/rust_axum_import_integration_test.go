package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustFakeAxumImportDoesNotPersistRoute checks exact package evidence.
func TestRustFakeAxumImportDoesNotPersistRoute(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "AxumFake.rs" && node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkAxum {
			t.Fatalf("fake Axum route=%+v", node)
		}
	}
}
