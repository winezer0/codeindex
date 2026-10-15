package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaSpringRouteMethods checks persisted per-method Spring routes and providers.
func TestIndexJavaSpringRouteMethods(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-spring-route-methods", DefaultConfig())
	want := map[string]bool{"http::GET::/api/items/{p1}": false, "http::POST::/api/items/{p1}": false}
	routeIDs := map[string]bool{}
	contractIDs := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindContract {
			contract, _ := node.Meta[basetypes.MetaContractID].(string)
			if _, ok := want[contract]; ok {
				contractIDs[node.ID] = true
			}
		}
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkSpring {
			continue
		}
		contract, _ := node.Meta[basetypes.MetaContractID].(string)
		if _, ok := want[contract]; !ok {
			t.Errorf("unexpected Spring route %q", contract)
			continue
		}
		want[contract] = true
		routeIDs[node.ID] = true
	}
	for contract, found := range want {
		if !found {
			t.Errorf("missing Spring contract %q", contract)
		}
	}
	provided := map[string]bool{}
	providedEvents := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeProvides {
			if contractIDs[edge.To] {
				provided[edge.To] = true
			}
			if routeIDs[edge.To] {
				providedEvents[edge.To] = true
			}
		}
	}
	if len(routeIDs) != len(want) || len(provided) != len(want) || len(providedEvents) != len(want) {
		t.Errorf("route nodes=%d, provider contract edges=%d, provider event edges=%d, want %d", len(routeIDs), len(provided), len(providedEvents), len(want))
	}
}
