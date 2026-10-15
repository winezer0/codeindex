package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpSameArityOverloadStaysUnresolvedAfterIndexing checks that indexing preserves ambiguous call evidence.
func TestCSharpSameArityOverloadStaysUnresolvedAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "Overloads.cs" && node.Kind == basetypes.KindMethod && node.Name == "Run" {
			owner = node.ID
			break
		}
	}
	if owner == "" {
		t.Fatal("missing overload caller")
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "Overloads.cs" || edge.Kind != basetypes.EdgeCalls || edge.From != owner || edge.Line != 7 {
			continue
		}
		if !basetypes.IsUnresolvedTarget(edge.To) {
			t.Fatalf("ambiguous overload call resolved to %s", edge.To)
		}
		return
	}
	t.Fatal("missing indexed overload call")
}

// TestCSharpDifferentArityOverloadResolvesAfterIndexing checks unique arity evidence survives Phase 3.
func TestCSharpDifferentArityOverloadResolvesAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner, target := "", ""
	params := map[string]bool{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "Overloads.cs" || node.Kind != basetypes.KindMethod {
			continue
		}
		if node.Name == "RunUnique" {
			owner = node.ID
		}
		if node.Name == "Convert" && node.TypeName == "ArityBox" && node.ArgCount != nil && node.ArgCount.Contains(1) {
			target = node.ID
		}
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeParamOf && edge.To == target {
			params[edge.From] = true
		}
	}
	if owner == "" || target == "" {
		t.Fatalf("owner=%q target=%q", owner, target)
	}
	seenCall, seenArg, seenResult := false, false, false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "Overloads.cs" || edge.Line != 16 {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeCalls:
			if edge.From == owner {
				seenCall = true
				if edge.To != target {
					t.Fatalf("unique overload target=%q, want %q", edge.To, target)
				}
			}
		case basetypes.EdgeArgOf:
			if edge.To == target || params[edge.To] {
				seenArg = true
			}
		case basetypes.EdgeReturnsTo:
			if edge.From == target && basetypes.ToNodeFromID(edge.To).Name == "output" {
				seenResult = true
			}
		}
	}
	if !seenCall || !seenArg || !seenResult {
		t.Fatalf("call=%v arg_of=%v returns_to=%v", seenCall, seenArg, seenResult)
	}
}
