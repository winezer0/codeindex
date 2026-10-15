package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoWrappedCallSurvivesIndexing checks exact call ownership and argument slots after Phase 1-3.
func TestGoWrappedCallSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	caller, target := "", ""
	params := map[string]int{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "WrappedCalls.go" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "invokeWrapped" {
			caller = node.ID
		}
		if node.Kind == basetypes.KindFunction && node.Name == "wrappedTarget" {
			target = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "first" {
			params[node.ID] = 1
		}
		if node.Kind == basetypes.KindParam && node.Name == "second" {
			params[node.ID] = 2
		}
	}
	if caller == "" || target == "" || len(params) != 2 {
		t.Fatal("missing callable identities")
	}
	calls := 0
	slots := map[int]int{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "WrappedCalls.go" || edge.Line != 8 {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls && edge.To == target {
			if edge.From != caller {
				t.Fatalf("wrong caller=%s", edge.From)
			}
			calls++
		}
		if edge.Kind == basetypes.EdgeArgOf && params[edge.To] != 0 {
			slots[params[edge.To]]++
		}
	}
	if calls != 1 || slots[1] != 1 || slots[2] != 1 {
		t.Fatalf("calls=%d slots=%v", calls, slots)
	}
}
