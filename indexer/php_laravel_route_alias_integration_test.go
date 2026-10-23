package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/resolver/contracts"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPLaravelRouteAlias checks persisted facade and handler facts.
func TestIndexPHPLaravelRouteAlias(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-laravel-route-alias", DefaultConfig())
	var routes int
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkLaravel {
			continue
		}
		if node.Meta[basetypes.MetaContractID] != "http::GET::/users" {
			t.Fatalf("unexpected Laravel route: %#v", node.Meta)
		}
		handlers, _ := node.Meta[basetypes.MetaRouteHandlers].([]string)
		if len(handlers) != 1 || handlers[0] != `App\Http\Controllers\UserController.index` {
			t.Fatalf("route handlers = %#v", handlers)
		}
		routes++
	}
	if routes != 1 {
		t.Fatalf("Laravel routes=%d", routes)
	}
	if _, err := contracts.Resolve(graph, contracts.Options{Context: t.Context()}); err != nil {
		t.Fatal(err)
	}
	var routeID, contractID, correctID string
	wrongIDs := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaContractID] == "http::GET::/users" {
			routeID = node.ID
		}
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaContractID] == "http::GET::/users" {
			contractID = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "index" {
			if node.PkgName == `App\Http\Controllers` && node.TypeName == `app\http\controllers\usercontroller` {
				correctID = node.ID
			} else {
				wrongIDs[node.ID] = true
			}
		}
	}
	if routeID == "" || contractID == "" || correctID == "" || len(wrongIDs) != 2 {
		t.Fatalf("route=%q contract=%q correct=%q wrong=%#v", routeID, contractID, correctID, wrongIDs)
	}
	var correct int
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeProvides || (edge.To != routeID && edge.To != contractID) {
			continue
		}
		if wrongIDs[edge.From] {
			t.Fatalf("unrelated controller provides route: %#v", edge)
		}
		if edge.From == correctID && edge.To == contractID {
			correct++
		}
	}
	if correct != 1 {
		t.Fatalf("UserController provides=%d", correct)
	}
}
