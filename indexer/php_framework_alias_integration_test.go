package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPFrameworkAliases checks persisted framework attribute facts.
func TestIndexPHPFrameworkAliases(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-framework-aliases", DefaultConfig())
	var event, message, observer, table int
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil {
			continue
		}
		if edge.Kind == basetypes.EdgeConsumes && edge.Meta[basetypes.MetaSymfonyEvent] == "App\\Event\\Created" {
			event++
		}
		if edge.Kind == basetypes.EdgeConsumes && edge.Meta[basetypes.MetaSymfonyMessage] == "App\\Message\\Created" {
			message++
		}
		if edge.Meta[basetypes.MetaLaravelObserver] == "App\\Observer\\UserObserver" {
			observer++
		}
		if edge.Kind == basetypes.EdgeModelsTable && edge.Meta[basetypes.MetaTableName] == "actual_orders" {
			table++
		}
	}
	if event != 1 || message != 1 || observer != 1 || table != 1 {
		t.Fatalf("event=%d message=%d observer=%d table=%d", event, message, observer, table)
	}
}
