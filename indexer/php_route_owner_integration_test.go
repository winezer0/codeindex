package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexPHPSameLineRouteCallsKeepOwners(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-route-owner", DefaultConfig())
	owners := make(map[string]string)
	routes := make(map[string]string)
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindMethod && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute {
			path, _ := node.Meta[basetypes.MetaPath].(string)
			routes[path] = node.ID
		}
	}
	got := make(map[string]string)
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeEmits {
			continue
		}
		for path, routeID := range routes {
			if edge.To == routeID {
				got[path] = edge.From
			}
		}
	}
	if got["/first"] != owners["first"] || got["/second"] != owners["second"] {
		t.Fatalf("persisted route owners=%v, want first=%s second=%s", got, owners["first"], owners["second"])
	}
}
