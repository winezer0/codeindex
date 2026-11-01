package indexer_test

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexCtx_ForceRouteMapAddsProjectLevelRouteFacts(t *testing.T) {
	t.Setenv("GOWORK", "off")
	cfg := DefaultConfig()
	cfg.RouteMapMode = "force"
	fixture := NewRepoFixture().SetGoMod("example.com/routemap").AddGoFiles(map[string]string{
		"routes.go": `package app

import "net/http"

const apiPrefix = "/api"

func handler(http.ResponseWriter, *http.Request) {}

func register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+apiPrefix+"/users", handler)
}

func setup() {
	mux := http.NewServeMux()
	register(mux)
}`,
	})
	graph, _, _ := IndexFixture(t, fixture, cfg)
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute && node.Meta[basetypes.MetaRouterFrameworkProof] == "routemap" {
			return
		}
	}
	t.Fatal("force routemap did not add a route fact")
}

// TestIndexCtxRouteMapComparison verifies the project-level gain over parser-only facts.
func TestIndexCtxRouteMapComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file routemap comparison fixture in short mode")
	}
	t.Setenv("GOWORK", "off")
	fixture := routeMapFixturePath(t)
	without := indexRouteFixture(t, fixture, "off")
	with := indexRouteFixture(t, fixture, "force")

	if len(without) != 0 {
		t.Fatalf("parser-only index unexpectedly extracted routes: %#v", without)
	}
	if len(with) != 3 {
		t.Fatalf("routemap index extracted %d routes, want 3: %#v", len(with), with)
	}

	users, ok := with["GET /api/users/{p1}"]
	if !ok {
		t.Fatalf("routemap index missing cross-file route: %#v", with)
	}
	// Persisted events now agree with the contract after unique handler binding.
	if users.proof != "routemap" || users.state != basetypes.RouterResolutionResolved {
		t.Fatalf("cross-file route metadata = %#v", users)
	}

	admin, ok := with["GET /api/admin"]
	if !ok {
		t.Fatalf("routemap index missing conditional route: %#v", with)
	}
	if admin.proof != "routemap" || !admin.conditional {
		t.Fatalf("conditional route metadata = %#v", admin)
	}
	health, ok := with["GET /health"]
	if !ok || health.proof != "routemap" || health.state != basetypes.RouterResolutionResolved {
		t.Fatalf("struct receiver route metadata = %#v", health)
	}

	t.Logf("parser-only routes=%d, routemap routes=%d, added=%d", len(without), len(with), len(with)-len(without))
}

func routeMapFixturePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate route map integration test")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "vulndemo", "others", "go-routemap-multilevel")
}

type indexedRoute struct {
	proof       string
	state       string
	conditional bool
}

func indexRouteFixture(t *testing.T, fixture, mode string) map[string]indexedRoute {
	t.Helper()
	cfg := DefaultConfig()
	cfg.RouteMapMode = mode
	idx, graph := NewIndexerForTest(t, cfg)
	t.Cleanup(func() { _ = idx.Close() })
	if _, err := idx.IndexCtx(t.Context(), fixture); err != nil {
		t.Fatalf("IndexCtx(%s) failed: %v", mode, err)
	}
	return collectIndexedRoutes(t, graph)
}

func collectIndexedRoutes(t *testing.T, graph *graph_memory.Graph) map[string]indexedRoute {
	t.Helper()
	result := make(map[string]indexedRoute)
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		method, _ := node.Meta[basetypes.MetaHTTPMethod].(string)
		path, _ := node.Meta[basetypes.MetaPath].(string)
		proof, _ := node.Meta[basetypes.MetaRouterFrameworkProof].(string)
		state, _ := node.Meta[basetypes.MetaRouterResolutionState].(string)
		diagnostics, _ := node.Meta[basetypes.MetaRouterDiagnostics].([]string)
		conditional := false
		for _, diagnostic := range diagnostics {
			if diagnostic == "conditional_registration" {
				conditional = true
				break
			}
		}
		result[method+" "+path] = indexedRoute{proof: proof, state: state, conditional: conditional}
	}
	return result
}
