package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPAttributeTextDoesNotFabricateFacts checks indexed attribute targets and tables.
func TestIndexPHPAttributeTextDoesNotFabricateFacts(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-attribute-collision", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeConsumes {
			t.Errorf("fabricated consume edge: %#v", edge)
		}
	}
	conventional := false
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindTable {
			continue
		}
		if node.Name == "forged" {
			t.Errorf("fabricated table: %#v", node)
		}
		if node.Name == "users" {
			conventional = true
		}
	}
	if !conventional {
		t.Error("missing conventional users table")
	}
}
