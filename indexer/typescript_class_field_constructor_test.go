package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptClassFieldConstructorKeepsReceiverEvidence checks indexed calls.
func TestTypeScriptClassFieldConstructorKeepsReceiverEvidence(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeCalls || filepath.Base(edge.SourceFile) != "ClassFieldConstructor.ts" {
			continue
		}
		if edge.Line != 7 && edge.Line != 13 {
			continue
		}
		seen[edge.Line] = true
		if edge.Line == 7 && (edge.Meta[basetypes.MetaReceiverType] != "Service" || basetypes.IsUnresolvedTarget(edge.To) || basetypes.ToNodeFromID(edge.To).Name != "runConstructed") {
			t.Fatalf("confirmed field constructor lost resolved receiver: %v", edge)
		}
		if edge.Line == 13 && (basetypes.ToNodeFromID(edge.To).Method != "runConstructed" || edge.Meta[basetypes.MetaReceiverType] == "Service" || !basetypes.IsUnresolvedTarget(edge.To)) {
			t.Fatalf("shadowed constructor claimed Service.runConstructed: %v", edge)
		}
	}
	if !seen[7] || !seen[13] || len(seen) != 2 {
		t.Fatalf("field constructor call sites=%v, want lines 7 and 13", seen)
	}
}
