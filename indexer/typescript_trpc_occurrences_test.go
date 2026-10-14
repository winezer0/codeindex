package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptTRPCOccurrencesPersist checks provider and consumer locations.
func TestTypeScriptTRPCOccurrencesPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	lines := map[int]bool{}
	ids := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "TRPCOccurrences.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkTRPC {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "appRouter.user" || node.StartCol <= 0 || ids[node.ID] {
			t.Fatalf("unexpected tRPC event: %#v", node)
		}
		ids[node.ID] = true
		lines[node.StartLine] = true
	}
	if len(lines) != 3 || !lines[1] || !lines[2] || !lines[3] {
		t.Fatalf("indexed tRPC occurrences=%v", lines)
	}
}
