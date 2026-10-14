package indexer_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// assertReboundReceiverFacts checks that indexing does not revive stale type or import evidence.
func assertReboundReceiverFacts(t *testing.T, store graph_store.Store) {
	t.Helper()
	assertScopedChainFacts(t, store)
	assertModuleImportFacts(t, store)
	assertRepeatedImportFacts(t, store)
	assertFactoryChainFacts(t, store)
	assertRepeatedMethodFacts(t, store)
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	owners := map[int]string{9: "rebound", 13: "imported", 18: "retained"}
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.SourceFile != "rebound.py" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "execute" {
			continue
		}
		seen[edge.Line]++
		if owner := nodes[edge.From]; owner == nil || owner.Name != owners[edge.Line] {
			t.Errorf("wrong owner at %d: %v", edge.Line, owner)
		}
		want := ""
		if edge.Line == 18 {
			want = "Service"
		}
		got, _ := edge.Meta[basetypes.MetaReceiverType].(string)
		if got != want || edge.SourceCol != 5 {
			t.Errorf("call at %d: receiver=%q column=%d", edge.Line, got, edge.SourceCol)
		}
		if edge.Meta[basetypes.MetaImportPath] != nil {
			t.Errorf("stale import at %d: %v", edge.Line, edge.Meta)
		}
	}
	for _, line := range []int{9, 13, 18} {
		if seen[line] != 1 {
			t.Errorf("line %d calls=%d", line, seen[line])
		}
	}
}

// assertRepeatedMethodFacts preserves separate declarations without assuming a unique chain target.
func assertRepeatedMethodFacts(t *testing.T, store graph_store.Store) {
	t.Helper()
	declarations := map[string]int{}
	want := map[int]string{2: "Child", 3: "Other", 9: "First", 12: "Second"}
	seenDeclarations := map[int]int{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		if node.FilePath == "method_chains.py" && (node.Name == "child" || node.Name == "rewritten") {
			declarations[node.ID] = node.StartLine
			seenDeclarations[node.StartLine]++
			if node.Meta[basetypes.MetaReturnType] != want[node.StartLine] {
				t.Errorf("wrong declaration: %+v", node)
			}
		}
	}
	returns := map[int]int{}
	seen := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if line := declarations[edge.From]; line != 0 && edge.Kind == basetypes.EdgeReturns {
			returns[line]++
			if basetypes.ToNodeFromID(edge.To).Name != want[line] {
				t.Errorf("wrong return: %+v", edge)
			}
		}
		if edge.SourceFile != "method_chains.py" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "execute" {
			continue
		}
		seen++
		if edge.Line != 7 || edge.SourceCol != 5 || edge.Meta[basetypes.MetaChainType] != nil {
			t.Errorf("unexpected repeated-method chain: %+v", edge)
		}
	}
	if seen != 1 {
		t.Fatalf("repeated-method calls=%d", seen)
	}
	for line := range want {
		if seenDeclarations[line] != 1 || returns[line] != 1 {
			t.Errorf("line=%d nodes=%d returns=%d", line, seenDeclarations[line], returns[line])
		}
	}
}

// assertFactoryChainFacts preserves visible factory evidence without reviving shadowed annotations.
func assertFactoryChainFacts(t *testing.T, store graph_store.Store) {
	t.Helper()
	want := map[int]string{5: "Product", 8: "", 12: ""}
	owners := map[int]string{5: "known_factory", 8: "shadowed_factory", 12: "replaced_factory"}
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.SourceFile != "factories.py" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "execute" {
			continue
		}
		seen[edge.Line]++
		if got, _ := edge.Meta[basetypes.MetaChainType].(string); got != want[edge.Line] || edge.SourceCol != 5 {
			t.Errorf("unexpected factory chain: %+v", edge)
		}
		if owner := nodes[edge.From]; owner == nil || owner.Name != owners[edge.Line] {
			t.Errorf("wrong factory owner: %+v", edge)
		}
	}
	for line := range want {
		if seen[line] != 1 {
			t.Errorf("line=%d count=%d", line, seen[line])
		}
	}
}

// assertRepeatedImportFacts verifies import path and symbol are selected from one source binding.
func assertRepeatedImportFacts(t *testing.T, store graph_store.Store) {
	t.Helper()
	want := map[int][2]string{3: {"first", "execute"}, 6: {"second", "execute"}, 9: {"first", "older"}, 12: {"second", "newer"}}
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.SourceFile != "repeated_alias.py" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		seen[edge.Line]++
		expected := want[edge.Line]
		if edge.Meta[basetypes.MetaImportPath] != expected[0] || basetypes.ToNodeFromID(edge.To).Name != expected[1] || edge.SourceCol != 5 {
			t.Errorf("unexpected import call: %+v", edge)
		}
	}
	for line := range want {
		if seen[line] != 1 {
			t.Errorf("line=%d count=%d", line, seen[line])
		}
	}
}

// assertModuleImportFacts preserves the source-ordered module import evidence through indexing.
func assertModuleImportFacts(t *testing.T, store graph_store.Store) {
	t.Helper()
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.SourceFile != "module_rebound.py" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "execute" {
			continue
		}
		seen[edge.Line]++
		want := ""
		if edge.Line == 10 {
			want = "external"
		}
		if got, _ := edge.Meta[basetypes.MetaImportPath].(string); got != want {
			t.Errorf("line=%d import=%q want=%q", edge.Line, got, want)
		}
		if edge.SourceCol != 5 {
			t.Errorf("column=%d", edge.SourceCol)
		}
	}
	for _, line := range []int{5, 10} {
		if seen[line] != 1 {
			t.Errorf("line=%d calls=%d", line, seen[line])
		}
	}
}

// assertScopedChainFacts verifies scoped chain evidence survives both graph backends.
func assertScopedChainFacts(t *testing.T, store graph_store.Store) {
	t.Helper()
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.SourceFile != "chains.py" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "execute" {
			continue
		}
		seen[edge.Line]++
		want := ""
		if edge.Line == 9 {
			want = "Child"
		}
		if got, _ := edge.Meta[basetypes.MetaChainType].(string); got != want {
			t.Errorf("line=%d chain=%q want=%q", edge.Line, got, want)
		}
		if edge.SourceCol != 5 {
			t.Errorf("line=%d column=%d", edge.Line, edge.SourceCol)
		}
	}
	for _, line := range []int{9, 12, 17} {
		if seen[line] != 1 {
			t.Errorf("line=%d count=%d", line, seen[line])
		}
	}
}
