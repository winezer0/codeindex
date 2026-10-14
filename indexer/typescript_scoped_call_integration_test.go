package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptScopedCallReceiverEvidencePersists checks Phase 1-3 call metadata.
func TestTypeScriptScopedCallReceiverEvidencePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[int]string{6: "Alpha", 11: "Beta"}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if expected, ok := want[edge.Line]; ok {
			if edge.Meta[basetypes.MetaReceiverType] != expected {
				t.Errorf("line %d receiver type=%v, want %s", edge.Line, edge.Meta[basetypes.MetaReceiverType], expected)
			}
			delete(want, edge.Line)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing scoped calls: %v", want)
	}
}
