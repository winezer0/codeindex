package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoMethodExpressionSurvivesIndexing checks pointer method expressions retain receiver evidence through Phase 3.
func TestGoMethodExpressionSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	want := map[string]bool{
		"MethodExpressionWorker":      false,
		"MethodExpressionValueWorker": false,
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "MethodExpression.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		receiverType, expected := edge.Meta[basetypes.MetaReceiverType].(string)
		if target.Name != "Run" || !expected {
			continue
		}
		if target.TypeName != receiverType {
			t.Fatalf("indexed method expression target=%#v", target)
		}
		want[receiverType] = true
	}
	for receiverType, found := range want {
		if !found {
			t.Fatalf("missing indexed Go method expression receiver %s", receiverType)
		}
	}
}
