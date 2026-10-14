package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoQualifiedGenericCompositeSurvivesIndexing checks imported generic composite receivers retain package evidence through Phase 3.
func TestGoQualifiedGenericCompositeSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "GenericQualified.go" || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Method != "Close" {
			continue
		}
		if edge.Meta[basetypes.MetaReceiverType] != "Worker" || edge.Meta[basetypes.MetaImportPath] != "example.com/widgets" {
			t.Fatalf("indexed generic qualified receiver metadata=%#v", edge.Meta)
		}
		return
	}
	t.Fatal("missing indexed generic qualified receiver call")
}
