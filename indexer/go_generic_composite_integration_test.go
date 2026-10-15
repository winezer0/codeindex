package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoGenericCompositeLiteralSurvivesIndexing checks generic composite receiver evidence survives Phase 1–3.
func TestGoGenericCompositeLiteralSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "GenericComposite.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if basetypes.ToNodeFromID(edge.To).Name != "Run" {
			continue
		}
		if receiver, ok := edge.Meta[basetypes.MetaReceiverType].(string); !ok || receiver != "GenericLiteralBox" {
			t.Fatalf("Run receiver = %v, want GenericLiteralBox", edge.Meta[basetypes.MetaReceiverType])
		}
		return
	}
	t.Fatal("missing GenericLiteralBox.Run call")
}
