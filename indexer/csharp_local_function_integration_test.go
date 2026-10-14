package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpLocalFunctionDoesNotLeakFactsToOuterMethod checks owner boundaries after Phase 3.
func TestCSharpLocalFunctionDoesNotLeakFactsToOuterMethod(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "LocalFunction.cs" && node.Kind == basetypes.KindMethod && node.Name == "Run" {
			owner = node.ID
			break
		}
	}
	if owner == "" {
		t.Fatal("missing Run method")
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "LocalFunction.cs" && edge.Kind == basetypes.EdgeReads && edge.From == owner && edge.Line == 4 {
			t.Fatalf("local function read leaked to Run after indexing: %#v", edge)
		}
	}
}

// TestCSharpLambdaDoesNotLeakFactsToOuterMethod checks lambda owner boundaries after Phase 3.
func TestCSharpLambdaDoesNotLeakFactsToOuterMethod(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "Lambda.cs" && node.Kind == basetypes.KindMethod && node.Name == "Run" {
			owner = node.ID
			break
		}
	}
	if owner == "" {
		t.Fatal("missing Run method")
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "Lambda.cs" && edge.Kind == basetypes.EdgeReads && edge.From == owner && edge.Line == 5 {
			t.Fatalf("lambda read leaked to Run after indexing: %#v", edge)
		}
	}
}
