package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptExpressKeepsDistinctHandlers checks Phase 1-3 route occurrences.
func TestTypeScriptExpressKeepsDistinctHandlers(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	handlers := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "ExpressOccurrences.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkExpress || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "/occurrences" || node.Meta[basetypes.MetaHTTPMethod] != "GET" {
			t.Fatalf("unexpected Express event: %#v", node)
		}
		if names, ok := node.Meta[basetypes.MetaRouteHandlers].([]string); ok && len(names) == 1 {
			handlers[names[0]] = true
		}
	}
	if !handlers["firstOccurrenceHandler"] || !handlers["secondOccurrenceHandler"] || len(handlers) != 2 {
		t.Fatalf("indexed Express handlers=%v", handlers)
	}
}
