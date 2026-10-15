package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptNestStaticRoutePathsPersist keeps only literal route evidence.
func TestTypeScriptNestStaticRoutePathsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	count := 0
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "NestStaticPaths.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkNestJS || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "/api/ok" || node.Meta[basetypes.MetaHTTPMethod] != "GET" || node.StartLine != 6 {
			t.Fatalf("unverified persisted Nest route: %#v", node)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("confirmed Nest routes=%d, want 1", count)
	}
}
