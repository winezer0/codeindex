package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPRelativeScopedCalls checks self and parent targets while keeping static late bound.
func TestIndexPHPRelativeScopedCalls(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-relative-scoped", DefaultConfig())
	want := map[int]string{7: "B", 8: "A", 9: "*"}
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeArgOf && edge.Line == 9 {
			if target := basetypes.ToNodeFromID(edge.To); target.TypeName == "B" {
				t.Errorf("late-bound argument resolved to B: %#v", edge)
			}
		}
		if edge == nil || edge.Kind != basetypes.EdgeCalls || want[edge.Line] == "" {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Method != "ping" && target.Name != "ping" {
			continue
		}
		seen[edge.Line] = true
		if target.TypeName != want[edge.Line] {
			t.Errorf("line %d target=%#v edge=%#v", edge.Line, target, edge)
		}
	}
	for line := range want {
		if !seen[line] {
			t.Errorf("missing call on line %d", line)
		}
	}
}
