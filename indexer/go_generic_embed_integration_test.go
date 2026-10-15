package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoGenericEmbedKeepsOuterTypeAfterIndexing checks the composition target.
func TestGoGenericEmbedKeepsOuterTypeAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	holderID, boxID := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "GenericEmbed.go" || node.Kind != basetypes.KindType {
			continue
		}
		if node.Name == "GenericHolder" {
			holderID = node.ID
		}
		if node.Name == "GenericBox" {
			boxID = node.ID
		}
	}
	if holderID == "" || boxID == "" {
		t.Fatalf("holder=%q box=%q", holderID, boxID)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeComposes && edge.From == holderID {
			if edge.To != boxID {
				t.Fatalf("composition target=%q, want %q", edge.To, boxID)
			}
			return
		}
	}
	t.Fatal("missing generic composition")
}
