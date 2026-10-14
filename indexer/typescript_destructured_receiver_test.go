package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTSDestructuredReceiverDoesNotBorrowContainerField checks indexed receiver proof.
func TestTSDestructuredReceiverDoesNotBorrowContainerField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-destructured-receiver", DefaultConfig())
	var boxValue string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindField && node.Name == "value" && node.Meta[basetypes.MetaReceiver] == "Box" {
			boxValue = node.ID
		}
	}
	if boxValue == "" {
		t.Fatal("missing indexed Box.value contrast")
	}
	unresolved := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "DestructuredReceiver.ts" || edge.Line != 5 || edge.Kind != basetypes.EdgeReads {
			continue
		}
		if edge.To == boxValue {
			t.Fatalf("indexed x.value borrowed Box.value: %#v", edge)
		}
		if target := basetypes.ToNodeFromID(edge.To); target.Name == "value" && !target.IsResolved && edge.Meta[basetypes.MetaReceiverType] == nil {
			unresolved++
		}
	}
	if unresolved != 1 {
		t.Fatalf("unresolved indexed x.value reads=%d, want 1", unresolved)
	}
}
