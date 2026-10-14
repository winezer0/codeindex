package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPUnknownPropertyReassignment preserves unresolved call targets.
func TestIndexPHPUnknownPropertyReassignment(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-property-reassignment", DefaultConfig())
	var calls int
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Meta[basetypes.MetaReceiver] != "$this->service" {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != "execute" && target.Method != "execute" {
			continue
		}
		if target.TypeName != "*" || edge.Meta[basetypes.MetaReceiverType] != nil {
			t.Fatalf("stale persisted property target: %#v meta=%#v", target, edge.Meta)
		}
		calls++
	}
	if calls != 1 {
		t.Fatalf("unresolved property calls=%d", calls)
	}
}
