package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppQtSignalOccurrencesSurviveIndexing checks distinct owners and comments.
func TestCppQtSignalOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	owners := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "QtSignal.cpp" && node.Kind == basetypes.KindFunction {
			owners[node.ID] = node.Name
		}
	}
	facts := map[string]int{}
	cols := map[int]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "QtSignal.cpp" || edge.Kind != basetypes.EdgeEmits || len(edge.Vias) != 1 || edge.Vias[0] != basetypes.ViaQtSignal {
			continue
		}
		name, _ := edge.Meta[basetypes.MetaSignalName].(string)
		facts[owners[edge.From]+":"+name]++
		cols[edge.SourceCol] = true
	}
	if facts["first:ready"] != 1 || facts["second:changed"] != 1 || len(facts) != 2 || len(cols) != 2 || cols[0] {
		t.Fatalf("facts=%v columns=%v", facts, cols)
	}
}
