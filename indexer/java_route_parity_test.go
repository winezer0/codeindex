package indexer_test

import (
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestJavaSpringRouteBackendParity checks per-method route identity on both stores.
func TestJavaSpringRouteBackendParity(t *testing.T) {
	facts := map[string][]string{}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				disk, err := graph_sqlite.Open(":memory:")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := disk.Close(); err != nil {
						t.Error(err)
					}
				})
				store = disk
			}
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = true
			cfg.ParserOptions = pipeline.FullValueFlowOptions()
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := idx.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("java-spring-route-methods")); err != nil {
				t.Fatal(err)
			}
			if idx.SemanticMgr() == nil {
				t.Fatal("semantic phase disabled")
			}
			routes := map[string]string{}
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				if node == nil || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkSpring {
					continue
				}
				contract, _ := node.Meta[basetypes.MetaContractID].(string)
				routes[contract] = node.ID
			}
			for _, contract := range []string{"http::GET::/api/items/{p1}", "http::POST::/api/items/{p1}"} {
				if routes[contract] == "" {
					t.Fatalf("missing route %q", contract)
				}
			}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
				if edge == nil || edge.Kind != basetypes.EdgeProvides {
					continue
				}
				for contract, id := range routes {
					if edge.To == id {
						facts[backend] = append(facts[backend], contract+":"+edge.From+":"+edge.To)
					}
				}
			}
			slices.Sort(facts[backend])
			if len(facts[backend]) != 2 {
				t.Fatalf("route provider facts=%v, want two", facts[backend])
			}
		})
	}
	if !slices.Equal(facts["memory"], facts["sqlite"]) {
		t.Fatalf("memory=%v sqlite=%v", facts["memory"], facts["sqlite"])
	}
}
