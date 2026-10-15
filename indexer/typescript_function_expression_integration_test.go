package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptFunctionExpressionPersistsCallOwner checks indexed closure identity.
func TestTypeScriptFunctionExpressionPersistsCallOwner(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	closureID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindClosure && node.StartLine == 2 && strings.HasSuffix(node.FilePath, "FunctionExpression.ts") {
			closureID = node.ID
		}
	}
	if closureID == "" {
		t.Fatal("missing indexed function expression closure")
	}
	var call, capture bool
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "FunctionExpression.ts") {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 3 && basetypes.ToNodeFromID(edge.To).Name == "sink" {
			if edge.From != closureID {
				t.Fatalf("sink call owner=%q, want %q", edge.From, closureID)
			}
			call = true
		}
		if edge.Kind == basetypes.EdgeCaptures && edge.From == closureID && edge.Meta[basetypes.MetaName] == "secret" {
			capture = true
		}
	}
	if !call || !capture {
		t.Fatalf("indexed call=%v capture=%v", call, capture)
	}
}

// TestTypeScriptBlockScopedCapturePersists checks the outer binding after indexing.
func TestTypeScriptBlockScopedCapturePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var captureCount int
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCaptures || !strings.HasSuffix(edge.SourceFile, "CaptureBlockScope.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaName] != "input" || edge.Line != 3 || basetypes.ToNodeFromID(edge.From).NodeKind != basetypes.KindClosure {
			t.Fatalf("incorrect block-scoped capture: %#v", edge)
		}
		captureCount++
	}
	if captureCount != 1 {
		t.Fatalf("indexed input captures = %d, want 1", captureCount)
	}
}

// TestTypeScriptDestructuredDefaultCapturePersists checks default-value free variables.
func TestTypeScriptDestructuredDefaultCapturePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	captures := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCaptures || !strings.HasSuffix(edge.SourceFile, "CaptureDestructuredDefault.ts") {
			continue
		}
		if name, ok := edge.Meta[basetypes.MetaName].(string); ok {
			captures[name]++
		}
	}
	if captures["target"] != 1 || captures["alias"] != 0 {
		t.Fatalf("indexed captures=%v, want only target", captures)
	}
}
