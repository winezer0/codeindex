package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptTRPCProviderContractsPersist checks provider route names after indexing.
func TestTypeScriptTRPCProviderContractsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]bool{"users.list": false, "admin.remove": false, "settings.static": false}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "TrpcRoutes.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkTRPC {
			continue
		}
		path, _ := node.Meta[basetypes.MetaPath].(string)
		if _, ok := want[path]; ok {
			want[path] = true
		}
		if path == "users.remove" || path == "users.fake" || path == "settings.[key]" || strings.Contains(path, "\\") {
			t.Fatalf("incorrect persisted tRPC route %s", path)
		}
	}
	for path, found := range want {
		if !found {
			t.Errorf("missing persisted tRPC route %s", path)
		}
	}
}
