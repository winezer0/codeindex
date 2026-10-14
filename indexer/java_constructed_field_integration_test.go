package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaConstructedField keeps the constructed receiver's field identity.
func TestIndexJavaConstructedField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-constructed-field", DefaultConfig())
	count := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReads || edge.Line != 4 {
			continue
		}
		to := basetypes.ToNodeFromID(edge.To)
		if to.Name != "x" {
			continue
		}
		if to.TypeName != "Box" {
			t.Fatalf("field target receiver = %q, want Box", to.TypeName)
		}
		if basetypes.ToNodeFromID(edge.From).Name != "run" {
			t.Fatalf("field owner = %q, want run", edge.From)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("constructed field reads = %d, want 1", count)
	}
}
