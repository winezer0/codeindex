package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoClosureConstSurvivesIndexing checks closure constants retain their local read target through Phase 3.
func TestGoClosureConstSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	var closureID, labelID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ClosureConst.go" {
			continue
		}
		if node.Kind == basetypes.KindClosure {
			closureID = node.ID
		}
		if node.Kind == basetypes.KindLocal && node.Name == "label" {
			labelID = node.ID
		}
	}
	if closureID == "" || labelID == "" {
		t.Fatalf("indexed closure constant nodes missing: closure=%q label=%q", closureID, labelID)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "ClosureConst.go" && edge.Kind == basetypes.EdgeReads && edge.From == closureID && edge.To == labelID {
			return
		}
	}
	t.Fatal("missing indexed closure constant read")
}
