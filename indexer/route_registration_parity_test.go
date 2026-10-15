package indexer_test

import (
	"fmt"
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

// TestRouteRegistrationBackendParity preserves repeated attributes and independent blueprint owners.
// This deterministic identity regression is a core gate and also runs in short mode.
func TestRouteRegistrationBackendParity(t *testing.T) {
	fullOnly := pipeline.FullValueFlowOptions()
	fullOnly.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	for mode, options := range map[string]pipeline.ExtractOptions{
		"default": pipeline.DefaultExtractOptions(), "full": pipeline.FullValueFlowOptions(), "full-only": fullOnly,
	} {
		t.Run(mode, func(t *testing.T) {
			facts := map[string][]string{}
			for _, backend := range []string{"memory", "sqlite"} {
				t.Run(backend, func(t *testing.T) {
					store := routeRegistrationStore(t, backend)
					cfg := DefaultConfig()
					cfg.ParserOptions = options
					registry := tsmgr.NewRegistry()
					registry.RegisterAllWithOptions(options)
					idx, err := indexer.New(store, registry, cfg, nil)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := idx.Close(); err != nil {
							t.Error(err)
						}
					})
					result, err := idx.IndexCtx(t.Context(), otherFixturePath("route-registration-contracts"))
					if err != nil {
						t.Fatal(err)
					}
					assertRepeatedCallEndpoints(t, store, result)
					assertPythonArgumentShapes(t, store)
					assertPythonReceiverParameters(t, store)
					assertPythonBranchReceiverAlias(t, store)
					assertPythonImportedKeywords(t, store, options.StageEnabled(pipeline.StageFullValueFlow))
					assertPythonCallSiteFacts(t, store, options.StageEnabled(pipeline.StageFullValueFlow))
					facts[backend] = routeRegistrationFacts(t, store)
					assertReboundReceiverFacts(t, store)
				})
			}
			if !slices.Equal(facts["memory"], facts["sqlite"]) {
				t.Fatalf("memory=%v sqlite=%v", facts["memory"], facts["sqlite"])
			}
		})
	}
}

// routeRegistrationStore selects a backend without changing the indexed fixture.
func routeRegistrationStore(t *testing.T, backend string) graph_store.Store {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New()
	}
	store, err := graph_sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

// routeRegistrationFacts checks contract, handler, source position, and provider endpoints.
func routeRegistrationFacts(t *testing.T, store graph_store.Store) []string {
	t.Helper()
	want := map[string]int{
		"http::GET::/first|items": 4, "http::POST::/first|items": 4, "http::ANY::/second|items": 5,
		"http::GET::/items|first_items": 6, "http::GET::/items|second_items": 10,
	}
	nodes := map[string]*basetypes.Node{}
	routes := map[string]string{}
	seen := map[string]int{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
		if node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		handlers, _ := node.Meta[basetypes.MetaRouteHandlers].([]string)
		if values, ok := node.Meta[basetypes.MetaRouteHandlers].([]any); ok {
			for _, value := range values {
				handlers = append(handlers, fmt.Sprint(value))
			}
		}
		if len(handlers) != 1 {
			t.Fatalf("route handlers=%v", node.Meta)
		}
		key := fmt.Sprint(node.Meta[basetypes.MetaContractID]) + "|" + handlers[0]
		if want[key] == 0 || node.StartLine != want[key] {
			t.Errorf("unexpected route %s at %d", key, node.StartLine)
		}
		routes[node.ID] = key
		seen[key]++
	}
	for key := range want {
		if seen[key] != 1 {
			t.Errorf("%s count=%d", key, seen[key])
		}
	}
	var facts []string
	provided := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		key := routes[edge.To]
		if edge.Kind != basetypes.EdgeProvides || key == "" {
			continue
		}
		owner := nodes[edge.From]
		if owner == nil {
			t.Fatalf("provider owner missing: %+v", edge)
		}
		if key != fmt.Sprint(nodes[edge.To].Meta[basetypes.MetaContractID])+"|"+owner.Name {
			t.Errorf("wrong provider %s -> %s", owner.Name, key)
		}
		provided[key]++
		facts = append(facts, fmt.Sprintf("%s|%s|%s|%d", key, edge.From, edge.To, nodes[edge.To].StartLine))
	}
	for key := range want {
		if provided[key] != 1 {
			t.Errorf("%s providers=%d", key, provided[key])
		}
	}
	slices.Sort(facts)
	return facts
}
