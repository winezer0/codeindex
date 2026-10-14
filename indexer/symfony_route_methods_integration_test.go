package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexSymfonyRouteMethods checks persisted per-method route identities.
func TestIndexSymfonyRouteMethods(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "symfony-route-methods", DefaultConfig())
	want := map[string]string{
		"http::ANY::/aliased":     "ANY",
		"http::GET::/single":      "GET",
		"http::GET::/multi/{p1}":  "GET",
		"http::POST::/multi/{p1}": "POST",
	}
	seen := map[string]int{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkSymfony {
			continue
		}
		contract, _ := node.Meta[basetypes.MetaContractID].(string)
		method, ok := want[contract]
		if !ok || node.Meta[basetypes.MetaHTTPMethod] != method {
			t.Errorf("unexpected route: contract=%q meta=%#v", contract, node.Meta)
		}
		seen[contract]++
	}
	for contract := range want {
		if seen[contract] != 1 {
			t.Errorf("%s count=%d, want 1; routes=%#v", contract, seen[contract], seen)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("routes=%#v, want %#v", seen, want)
	}
}
