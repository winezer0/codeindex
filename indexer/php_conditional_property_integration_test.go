package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPConditionalPropertyDoesNotConfirmCall checks uncertain constructor writes survive indexing.
func TestIndexPHPConditionalPropertyDoesNotConfirmCall(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-conditional-property", DefaultConfig())
	seen := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Method != "ping" && target.Name != "ping" {
			continue
		}
		seen = true
		if target.TypeName == "A" || edge.Meta[basetypes.MetaReceiverType] == "A" {
			t.Errorf("confirmed conditional type: %#v", edge)
		}
	}
	if !seen {
		t.Error("missing ping call")
	}
}
