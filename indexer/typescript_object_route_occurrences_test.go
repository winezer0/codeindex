package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptObjectRoutesKeepOccurrences checks indexed Fastify and Hapi handlers.
func TestTypeScriptObjectRoutesKeepOccurrences(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	type routeKey struct{ framework, method, handler string }
	seen := map[routeKey]bool{}
	ids := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "ObjectRouteOccurrences.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaPath] != "/object-occurrences" {
			continue
		}
		framework, _ := node.Meta[basetypes.MetaFramework].(string)
		method, _ := node.Meta[basetypes.MetaHTTPMethod].(string)
		handlers, _ := node.Meta[basetypes.MetaRouteHandlers].([]string)
		if len(handlers) != 1 || node.StartLine <= 0 || node.StartCol <= 0 || ids[node.ID] {
			t.Fatalf("invalid route occurrence: %#v", node)
		}
		ids[node.ID] = true
		seen[routeKey{framework, method, handlers[0]}] = true
	}
	want := []routeKey{
		{basetypes.FrameworkFastify, "GET", "firstObjectHandler"},
		{basetypes.FrameworkFastify, "POST", "firstObjectHandler"},
		{basetypes.FrameworkFastify, "GET", "secondObjectHandler"},
		{basetypes.FrameworkFastify, "GET", "thirdObjectHandler"},
		{basetypes.FrameworkHapi, "GET", "firstObjectHandler"},
		{basetypes.FrameworkHapi, "POST", "firstObjectHandler"},
		{basetypes.FrameworkHapi, "GET", "secondObjectHandler"},
	}
	if len(seen) != len(want) {
		t.Fatalf("indexed route occurrences=%v", seen)
	}
	for _, key := range want {
		if !seen[key] {
			t.Fatalf("missing indexed route occurrence=%v", key)
		}
	}
}
