package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpPubSubOccurrencesSurviveIndexing checks each AST call position.
func TestCSharpPubSubOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owners := map[string]string{}
	keyID := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindEvent && node.Name == "TOPIC" {
			keyID = node.ID
		}
		if node.Kind == basetypes.KindEvent && node.Name == "COMMENT" {
			t.Fatal("comment created an event")
		}
		if filepath.Base(node.FilePath) == "PubSub.cs" && node.Kind == basetypes.KindMethod {
			owners[node.ID] = node.Name
		}
	}
	counts := map[string]int{}
	cols := map[int]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "PubSub.cs" && edge.Kind == basetypes.EdgeEmits && edge.To == keyID {
			counts[owners[edge.From]]++
			cols[edge.SourceCol] = true
		}
	}
	if keyID == "" || counts["First"] != 2 || counts["Second"] != 1 || len(counts) != 2 || len(cols) != 3 {
		t.Fatalf("topic=%q counts=%v columns=%v", keyID, counts, cols)
	}
}
