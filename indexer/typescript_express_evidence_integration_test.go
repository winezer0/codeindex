package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptExpressRoutesRequireSyntaxEvidence checks indexed route facts.
func TestTypeScriptExpressRoutesRequireSyntaxEvidence(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	routes := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "ExpressEvidence.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkExpress || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		path, _ := node.Meta[basetypes.MetaPath].(string)
		routes[path] = true
	}
	if len(routes) != 1 || !routes["/real"] {
		t.Fatalf("indexed Express routes=%v", routes)
	}
}

// TestTypeScriptExpressRequireShadowingPersistsOnlyRealRoute checks loader identity.
func TestTypeScriptExpressRequireShadowingPersistsOnlyRealRoute(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	found := false
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "ExpressRequireShadow.ts") ||
			node.Meta[basetypes.MetaFramework] != basetypes.FrameworkExpress ||
			node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "/real" || node.StartLine != 6 {
			t.Fatalf("shadowed require persisted an Express route: %+v", node)
		}
		found = true
	}
	if !found {
		t.Fatal("missing unshadowed CommonJS Express route")
	}
}
