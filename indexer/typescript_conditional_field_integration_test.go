package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptConditionalFieldKeepsOnlyProvenRead checks indexed field evidence.
func TestTypeScriptConditionalFieldKeepsOnlyProvenRead(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	before := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReads || !strings.HasSuffix(edge.SourceFile, "ConditionalField.ts") {
			continue
		}
		if edge.Line == 6 && edge.Meta[basetypes.MetaReceiverType] == "Left" {
			before = true
		}
		if edge.Line == 8 && !basetypes.IsUnresolvedTarget(edge.To) {
			t.Fatalf("conditional field resolved after assignment: %#v", edge)
		}
	}
	if !before {
		t.Fatal("missing proven field read before branch")
	}
}
