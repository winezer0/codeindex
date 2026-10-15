package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustPubSubOccurrencesSurviveIndexing checks static topics and call positions.
func TestRustPubSubOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	ids := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind != basetypes.KindEvent || filepath.Base(node.FilePath) != "PubSub.rs" {
			continue
		}
		transport, _ := node.Meta[basetypes.MetaTransport].(string)
		ids[transport+":"+node.Name] = node.ID
	}
	if ids["kafka:A"] == "" || ids["redis:B"] == "" || len(ids) != 2 {
		t.Fatalf("events=%v", ids)
	}
	count := map[string]int{}
	cols := map[int]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeEmits || filepath.Base(edge.SourceFile) != "PubSub.rs" {
			continue
		}
		switch edge.To {
		case ids["kafka:A"]:
			count["A"]++
			cols[edge.SourceCol] = true
		case ids["redis:B"]:
			count["B"]++
		}
	}
	if count["A"] != 2 || count["B"] != 1 || len(cols) != 2 || cols[0] {
		t.Fatalf("counts=%v cols=%v", count, cols)
	}
}
