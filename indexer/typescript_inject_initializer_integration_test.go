package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptInjectInitializerNeedsVisibleAngularImport checks indexed type evidence.
func TestTypeScriptInjectInitializerNeedsVisibleAngularImport(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "InjectInitializerShadow.ts") {
			continue
		}
		if edge.Line != 5 && edge.Line != 10 {
			continue
		}
		if basetypes.ToNodeFromID(edge.To).Method != "run" {
			continue
		}
		if edge.Line == 5 && edge.Meta[basetypes.MetaReceiverType] != "Service" {
			t.Fatalf("visible Angular inject type=%v", edge.Meta)
		}
		if edge.Line == 10 && edge.Meta[basetypes.MetaReceiverType] == "Service" {
			t.Fatalf("shadowed inject borrowed Angular type: %#v", edge)
		}
		seen[edge.Line] = true
	}
	if !seen[5] || !seen[10] {
		t.Fatalf("missing indexed member calls: %v", seen)
	}
}
