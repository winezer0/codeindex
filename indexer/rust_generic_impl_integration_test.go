package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustGenericImplCallSurvivesIndexing verifies generic receiver normalization through Phase 3.
func TestRustGenericImplCallSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	runID, getID := "", ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "GenericImpl.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "run" {
			runID = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "get" {
			getID = node.ID
		}
	}
	if runID == "" || getID == "" {
		t.Fatalf("run=%q get=%q", runID, getID)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "GenericImpl.rs" && edge.Kind == basetypes.EdgeCalls && edge.From == runID && edge.To == getID && edge.Meta[basetypes.MetaReceiverType] == "Boxed" {
			return
		}
	}
	t.Fatal("missing persisted generic impl call")
}
