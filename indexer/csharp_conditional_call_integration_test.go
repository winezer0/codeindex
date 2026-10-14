package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpConditionalCallSurvivesIndexing checks nullable method call evidence after Phase 3.
func TestCSharpConditionalCallSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner, method, value, pingValue := "", "", "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ConditionalCall.cs" {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Run" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Ping" {
			method = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "value" && node.StartLine == 10 {
			value = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "value" && node.StartLine == 2 {
			pingValue = node.ID
		}
	}
	if owner == "" || method == "" || value == "" || pingValue == "" {
		t.Fatalf("owner=%q method=%q value=%q pingValue=%q", owner, method, value, pingValue)
	}
	callFound := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "ConditionalCall.cs" || edge.Line != 7 || edge.From != owner {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls {
			callFound = true
			if edge.To != method || edge.Meta[basetypes.MetaReceiverType] != "ConditionalCallProfile" {
				t.Fatalf("conditional call=%#v, want target=%q receiver=ConditionalCallProfile", edge, method)
			}
		}
		if edge.Kind == basetypes.EdgeReads && basetypes.ToNodeFromID(edge.To).Name == "Ping" {
			t.Fatalf("conditional method persisted a field read: %#v", edge)
		}
	}
	if !callFound {
		t.Fatal("missing indexed conditional call")
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "ConditionalCall.cs" && edge.Kind == basetypes.EdgeArgOf && edge.Line == 11 && edge.From == value && edge.To == pingValue && edge.Meta[basetypes.MetaArgIndex] == 1 {
			return
		}
	}
	t.Fatal("missing indexed named conditional argument")
}
