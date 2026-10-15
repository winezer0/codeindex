package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustConfigOccurrencesSurviveIndexing checks repeated reads and exact owners.
func TestRustConfigOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners := map[string]string{}
	keyID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindConfigKey && node.Name == "TOKEN" {
			keyID = node.ID
		}
		if filepath.Base(node.FilePath) == "SameLine.rs" && node.StartLine == 13 && node.Kind == basetypes.KindFunction {
			if node.Name == "config_first" || node.Name == "config_second" {
				owners[node.Name] = node.ID
			}
		}
	}
	if keyID == "" || owners["config_first"] == "" || owners["config_second"] == "" {
		t.Fatalf("missing key=%q owners=%v", keyID, owners)
	}
	counts := map[string]int{}
	columns := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "SameLine.rs" && edge.Kind == basetypes.EdgeReadsConfig && edge.Line == 13 && edge.To == keyID {
			counts[edge.From]++
			columns[edge.SourceCol] = true
		}
	}
	if counts[owners["config_first"]] != 2 || counts[owners["config_second"]] != 1 || len(counts) != 2 || len(columns) != 3 {
		t.Fatalf("indexed config reads=%v columns=%v", counts, columns)
	}
}
