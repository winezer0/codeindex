package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustActixServerRunRequiresFactoryAfterIndexing checks persisted spawn evidence.
func TestRustActixServerRunRequiresFactoryAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "ActixRun.rs" && node.Kind == basetypes.KindFunction {
			owners[node.ID] = node.Name
		}
	}
	seen := 0
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "ActixRun.rs" || edge.Kind != basetypes.EdgeSpawns || len(edge.Vias) != 1 || edge.Vias[0] != basetypes.ViaActixServer {
			continue
		}
		seen++
		if owners[edge.From] != "main" || edge.Line != 4 || edge.SourceCol < 1 {
			t.Errorf("spawn=%+v owner=%q", edge, owners[edge.From])
		}
	}
	if seen != 1 {
		t.Fatalf("Actix spawn count=%d", seen)
	}
}
