package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptReassignedClassFieldKeepsCallUnresolved checks indexed this-field calls.
func TestTypeScriptReassignedClassFieldKeepsCallUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	before, after := false, false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "ReassignedClassField.ts") || edge.Meta[basetypes.MetaReceiver] != "this.service" {
			continue
		}
		if edge.Line == 7 && edge.Meta[basetypes.MetaReceiverType] == "FieldAlpha" {
			before = true
		}
		if edge.Line == 9 {
			if !basetypes.IsUnresolvedTarget(edge.To) || edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true {
				t.Fatalf("reassigned class field call resolved: %#v", edge)
			}
			after = true
		}
	}
	if !before || !after {
		t.Fatalf("missing class-field calls: before=%v after=%v", before, after)
	}
}
