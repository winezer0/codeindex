package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptDefaultParameterCapturePersists checks indexed closure capture evidence.
func TestTypeScriptDefaultParameterCapturePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	closureID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && filepath.Base(node.FilePath) == "DefaultParameterCapture.ts" && node.Kind == basetypes.KindClosure {
			closureID = node.ID
		}
	}
	if closureID == "" {
		t.Fatal("missing default parameter closure")
	}
	captures := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && filepath.Base(edge.SourceFile) == "DefaultParameterCapture.ts" && edge.Kind == basetypes.EdgeCaptures && edge.From == closureID {
			if edge.Meta[basetypes.MetaName] != "secret" || edge.Line != 2 {
				t.Fatalf("unexpected default capture: %#v", edge)
			}
			captures++
		}
	}
	if captures != 1 {
		t.Fatalf("default parameter captures=%d, want 1", captures)
	}
}
