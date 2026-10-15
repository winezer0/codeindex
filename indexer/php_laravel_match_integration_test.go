package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPLaravelMatchContracts checks independent persisted HTTP methods.
func TestIndexPHPLaravelMatchContracts(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-laravel-match", DefaultConfig())
	seen := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkLaravel {
			continue
		}
		contract, _ := node.Meta[basetypes.MetaContractID].(string)
		seen[contract] = node.ID
	}
	if len(seen) != 2 || seen["http::GET::/items"] == "" || seen["http::POST::/items"] == "" || seen["http::GET::/items"] == seen["http::POST::/items"] {
		t.Errorf("persisted contracts=%#v", seen)
	}
}
