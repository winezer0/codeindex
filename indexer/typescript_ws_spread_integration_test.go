package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptNestWebSocketSpreadKeepsConfirmedNamespace checks indexed contracts.
func TestTypeScriptNestWebSocketSpreadKeepsConfirmedNamespace(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	paths := map[string]int{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindEvent && filepath.Base(node.FilePath) == "NestWebSocketSpread.ts" && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkNestJS && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindWebSocket {
			paths[node.Name]++
		}
	}
	if len(paths) != 1 || paths["/known/event"] != 1 {
		t.Fatalf("indexed NestJS WebSocket paths=%v, want only /known/event", paths)
	}
}
