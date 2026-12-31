package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPRelativeScopedCalls checks self and parent targets while keeping static late bound.
func TestIndexPHPRelativeScopedCalls(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "php-relative-scoped", DefaultConfig())
	want := map[int]string{7: "b", 8: "a", 9: "*"}
	seen := map[int]bool{}
	nodes := make(map[string]*basetypes.Node)
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		nodes[node.ID] = node
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil {
			continue
		}
		target := edge.TargetIdentity()
		if node := nodes[edge.To]; node != nil {
			target = node.IdentityTarget()
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 9 {
			if target.TypeName == "b" {
				t.Errorf("late-bound argument resolved to B: %#v", edge)
			}
		}
		if edge.Kind != basetypes.EdgeCalls || want[edge.Line] == "" {
			continue
		}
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
