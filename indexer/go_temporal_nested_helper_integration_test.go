package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoTemporalNestedHelperNameSurvivesIndexing checks nested closure returns do not hide outer Temporal helper evidence.
func TestGoTemporalNestedHelperNameSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TemporalNestedHelper.go" || edge.Kind != basetypes.EdgeCalls || edge.Meta[basetypes.MetaTemporalKind] != "activity" {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalName] != "NestedDaily" || edge.Meta[basetypes.MetaTemporalNameOrigin] != "var_trace" {
			t.Fatalf("indexed nested Temporal helper metadata=%#v", edge.Meta)
		}
		return
	}
	t.Fatal("missing indexed nested Temporal helper call")
}
