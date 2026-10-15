package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoConfigOccurrencesSurviveIndexing checks all same-line reads and owners.
func TestGoConfigOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	owners := map[string]string{}
	keyID := ""
	escapedID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindConfigKey && node.Name == "TOKEN" {
			keyID = node.ID
		}
		if node.Kind == basetypes.KindConfigKey && node.Name == "PREA" {
			escapedID = node.ID
		}
		if node.Kind == basetypes.KindConfigKey && node.Name == `PRE\x41` {
			t.Fatal("escaped key was not decoded")
		}
		if filepath.Base(node.FilePath) == "Config.go" && node.Kind == basetypes.KindFunction && (node.Name == "configFirst" || node.Name == "configSecond") {
			owners[node.Name] = node.ID
		}
	}
	if keyID == "" || escapedID == "" || owners["configFirst"] == "" || owners["configSecond"] == "" {
		t.Fatalf("key=%q escaped=%q owners=%v", keyID, escapedID, owners)
	}
	counts := map[string]int{}
	cols := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "Config.go" && edge.Kind == basetypes.EdgeReadsConfig && edge.Line == 5 && edge.To == keyID {
			counts[edge.From]++
			cols[edge.SourceCol] = true
		}
	}
	if counts[owners["configFirst"]] != 2 || counts[owners["configSecond"]] != 1 || len(counts) != 2 || len(cols) != 3 {
		t.Fatalf("indexed reads=%v columns=%v", counts, cols)
	}
}
