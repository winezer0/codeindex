package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustCallResultDoesNotPersistArgumentAlias verifies a call result does not inherit its argument flow.
func TestRustCallResultDoesNotPersistArgumentAlias(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	inputID, outputID, sourceID := "", "", ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "CallResult.rs" {
			continue
		}
		if node.Kind == basetypes.KindParam && node.Name == "input" {
			inputID = node.ID
		}
		if node.Kind == basetypes.KindLocal && node.Name == "output" {
			outputID = node.ID
		}
		if node.Kind == basetypes.KindFunction && node.Name == "source" {
			sourceID = node.ID
		}
	}
	if inputID == "" || outputID == "" || sourceID == "" {
		t.Fatalf("input=%q output=%q source=%q", inputID, outputID, sourceID)
	}
	hasCallResult := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "CallResult.rs" && edge.Kind == basetypes.EdgeValueFlow && edge.From == inputID && edge.To == outputID {
			t.Fatalf("persisted call argument alias: %#v", edge)
		}
		if filepath.Base(edge.SourceFile) == "CallResult.rs" && edge.Kind == basetypes.EdgeReturnsTo && edge.From == sourceID && edge.To == outputID {
			hasCallResult = true
		}
	}
	if !hasCallResult {
		t.Fatal("missing persisted wrapped call-result edge")
	}
}
