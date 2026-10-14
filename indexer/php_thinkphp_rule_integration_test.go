package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPThinkPHPRuleContracts checks persisted methods exclude dynamic and invalid facts.
func TestIndexPHPThinkPHPRuleContracts(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-thinkphp-rule", DefaultConfig())
	contracts := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaFramework] == basetypes.FrameworkThinkPHP {
			contract, _ := node.Meta[basetypes.MetaContractID].(string)
			contracts[contract] = true
		}
	}
	if len(contracts) != 2 || !contracts["http::GET::/items"] || !contracts["http::POST::/items"] {
		t.Fatalf("persisted contracts = %#v", contracts)
	}
}
