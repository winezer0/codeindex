package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptUnnamedFastifyPluginPersists checks the exported router fact after indexing.
func TestTypeScriptUnnamedFastifyPluginPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var exported, route bool
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyPlugin.ts") {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRouterFact &&
			node.Meta[basetypes.MetaRouterOperation] == basetypes.RouterOperationExport &&
			node.Meta[basetypes.MetaRouterSymbol] == "FastifyPlugin" &&
			node.Meta[basetypes.MetaRouterParent] == "fastify" {
			exported = true
		}
		if node.Meta[basetypes.MetaFramework] == basetypes.FrameworkFastify &&
			node.Meta[basetypes.MetaPath] == "/items" &&
			node.Meta[basetypes.MetaHTTPMethod] == "GET" {
			route = true
		}
	}
	if !exported || !route {
		t.Fatalf("persisted Fastify export=%v route=%v", exported, route)
	}
}

// TestTypeScriptFastifyObjectPersistsOnlyStaticRouteValues verifies indexed route evidence.
func TestTypeScriptFastifyObjectPersistsOnlyStaticRouteValues(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	methods := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyObject.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkFastify || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		path, _ := node.Meta[basetypes.MetaPath].(string)
		method, _ := node.Meta[basetypes.MetaHTTPMethod].(string)
		if path != "/objects" || (method != "GET" && method != "POST") {
			t.Fatalf("unsupported persisted Fastify route: path=%q method=%q", path, method)
		}
		methods[method] = true
	}
	if len(methods) != 2 || !methods["GET"] || !methods["POST"] {
		t.Fatalf("persisted Fastify methods = %v, want GET and POST", methods)
	}
}

// TestTypeScriptFastifyObjectOverridesKeepConfirmedRoute checks spread write order after indexing.
func TestTypeScriptFastifyObjectOverridesKeepConfirmedRoute(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	count := 0
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyOverrides.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkFastify || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		count++
		if node.Meta[basetypes.MetaPath] != "/ordered" || node.Meta[basetypes.MetaHTTPMethod] != "PATCH" {
			t.Fatalf("unconfirmed persisted Fastify route: %v", node.Meta)
		}
	}
	if count != 1 {
		t.Fatalf("confirmed Fastify route count = %d, want 1", count)
	}
}

// TestTypeScriptHapiObjectPersistsOnlyStaticRouteValues checks indexed Hapi evidence.
func TestTypeScriptHapiObjectPersistsOnlyStaticRouteValues(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	methods := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "HapiObject.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkHapi || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		path, _ := node.Meta[basetypes.MetaPath].(string)
		method, _ := node.Meta[basetypes.MetaHTTPMethod].(string)
		if path != "/hapi-objects" || (method != "GET" && method != "POST") {
			t.Fatalf("unsupported persisted Hapi route: path=%q method=%q", path, method)
		}
		methods[method] = true
	}
	if len(methods) != 2 || !methods["GET"] || !methods["POST"] {
		t.Fatalf("persisted Hapi methods = %v, want GET and POST", methods)
	}
}

// TestTypeScriptObjectTemplatesPersistOnlyStaticContracts checks template evidence.
func TestTypeScriptObjectTemplatesPersistOnlyStaticContracts(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]string{"/fastify-template": "GET", "/hapi-template": "POST"}
	seen := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "ObjectTemplates.ts") || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		path, _ := node.Meta[basetypes.MetaPath].(string)
		method, _ := node.Meta[basetypes.MetaHTTPMethod].(string)
		if want[path] != method {
			t.Fatalf("unexpected template route: path=%q method=%q", path, method)
		}
		seen[path] = true
	}
	if len(seen) != len(want) {
		t.Fatalf("persisted template routes=%v, want %v", seen, want)
	}
}

// TestTypeScriptFastifyPrefixAppliesOnlyToPlugin checks parent route persistence.
func TestTypeScriptFastifyPrefixAppliesOnlyToPlugin(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var parent bool
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyParent.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkFastify || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "/parent" || node.Meta[basetypes.MetaHTTPMethod] != "GET" {
			t.Fatalf("unsupported parent Fastify route: %v", node.Meta)
		}
		parent = true
	}
	if !parent {
		t.Fatal("missing parent Fastify route")
	}
}

// TestTypeScriptFastifyArrowAppPersists checks an unnamed default arrow plugin.
func TestTypeScriptFastifyArrowAppPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var exported, route bool
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyArrowApp.ts") {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRouterFact && node.Meta[basetypes.MetaRouterOperation] == basetypes.RouterOperationExport && node.Meta[basetypes.MetaRouterParent] == "app" {
			exported = true
		}
		if node.Meta[basetypes.MetaFramework] == basetypes.FrameworkFastify && node.Meta[basetypes.MetaPath] == "/arrow-app" && node.Meta[basetypes.MetaHTTPMethod] == "GET" {
			route = true
		}
	}
	if !exported || !route {
		t.Fatalf("Fastify arrow export=%v route=%v", exported, route)
	}
}

// TestTypeScriptFastifyFactoryFormsPersist checks documented factory imports.
func TestTypeScriptFastifyFactoryFormsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]bool{"/named-factory": false, "/namespace-factory": false, "/commonjs-factory": false}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyFactories.ts") || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkFastify || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		path, _ := node.Meta[basetypes.MetaPath].(string)
		if _, ok := want[path]; !ok || node.Meta[basetypes.MetaHTTPMethod] != "GET" {
			t.Fatalf("unexpected Fastify factory route: %v", node.Meta)
		}
		want[path] = true
	}
	for path, found := range want {
		if !found {
			t.Errorf("missing persisted Fastify route %s", path)
		}
	}
}

// TestTypeScriptFastifyRequireShadowingPersistsOnlyRealMount checks loader identity.
func TestTypeScriptFastifyRequireShadowingPersistsOnlyRealMount(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	found := false
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "FastifyRequireShadow.ts") ||
			node.Meta[basetypes.MetaFramework] != basetypes.FrameworkFastify ||
			node.Meta[basetypes.MetaRouterOperation] != basetypes.RouterOperationMount {
			continue
		}
		if node.Meta[basetypes.MetaRouterRawPath] != "/real" || node.Meta[basetypes.MetaRouterSymbol] != "real" || node.StartLine != 10 {
			t.Fatalf("shadowed require persisted a false mount: %v", node.Meta)
		}
		found = true
	}
	if !found {
		t.Fatal("missing unshadowed CommonJS mount")
	}
}
