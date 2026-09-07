package queryserv_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/tools/queryserv"
	contract "github.com/winezer0/codeindex/tools/toolscontract"
)

// TestQueryRoutesGoSecCodeCoalescesParserAndContractProjections verifies the real Go fixture route contract.
func TestQueryRoutesGoSecCodeCoalescesParserAndContractProjections(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full go-sec-code indexing integration")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "vulndemo", "others", "go-sec-code"))
	if err != nil {
		t.Fatalf("resolve fixture: %v", err)
	}
	store := graph_memory.New()
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = 1
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.SemanticEnrichmentEnabled = false
	idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
	if err != nil {
		t.Fatalf("new indexer: %v", err)
	}
	if _, err := idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatalf("index fixture: %v", err)
	}
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatalf("new query service: %v", err)
	}
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	if err != nil {
		t.Fatalf("read nodes: %v", err)
	}
	paths := make([]string, 0)
	for _, node := range nodes {
		if node != nil && node.FilePath != "" {
			paths = append(paths, node.FilePath)
		}
	}
	result, err := service.QueryRoutes(t.Context(), contract.RouteQueryRequest{Paths: paths, Languages: []string{"go"}})
	if err != nil {
		t.Fatalf("query routes: %v", err)
	}
	if len(result.Routes) != 23 || len(result.Gaps) != 0 {
		for _, route := range result.Routes {
			t.Logf("route id=%s name=%q path=%q methods=%v file=%s line=%d handlers=%d", route.Route.ID, route.Route.Name, route.Path, route.Methods, route.Route.FilePath, route.Route.StartLine, len(route.Handlers))
		}
		t.Fatalf("routes=%d gaps=%d, want 23 fully bound routes", len(result.Routes), len(result.Gaps))
	}
	for _, route := range result.Routes {
		if route.Route.StartLine <= 0 {
			t.Errorf("route %q has no registration line: %#v", route.Path, route.Route)
		}
		for _, handler := range route.Handlers {
			if handler.StartLine <= 0 {
				t.Errorf("route %q handler %q has no line: %#v", route.Path, handler.Name, handler)
			}
		}
	}
}
