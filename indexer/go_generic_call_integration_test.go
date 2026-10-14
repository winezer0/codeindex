package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoGenericCallArgumentSurvivesIndexing checks generic calls preserve argument provenance through Phase 3.
func TestGoGenericCallArgumentSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	inputID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "GenericCall.go" && node.Kind == basetypes.KindParam && node.Name == "input" {
			inputID = node.ID
			break
		}
	}
	if inputID == "" {
		t.Fatal("missing generic call input parameter")
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "GenericCall.go" {
			continue
		}
		if edge.Kind != basetypes.EdgeArgOf || edge.From != inputID {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.NodeKind == basetypes.KindParam && target.Name == "value" && edge.Meta[basetypes.MetaArgIndex] == 1 {
			return
		}
	}
	t.Fatal("missing indexed generic call argument")
}
