package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPLaravelInstanceBinding checks concrete provider implementation evidence.
func TestIndexPHPLaravelInstanceBinding(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-laravel-instance", DefaultConfig())
	seen := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name == "Impl" && edge.Meta[basetypes.MetaProvidesFor] == "Contract" {
			seen = true
		}
	}
	if !seen {
		t.Error("missing Impl provides Contract edge")
	}
}
