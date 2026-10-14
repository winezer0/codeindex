package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptDynamicWebSocketKeysDoNotPersistRoutes checks static path evidence.
func TestTypeScriptDynamicWebSocketKeysDoNotPersistRoutes(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	paths := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindEvent && strings.HasSuffix(node.FilePath, "WebSocketDynamic.ts") && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindWebSocket {
			paths[node.Name] = true
		}
	}
	if !paths["/chat/saved"] || paths["/known"] || paths["/chat/topic"] || paths["/chat/dynamic"] {
		t.Fatalf("indexed websocket paths=%v", paths)
	}
}
