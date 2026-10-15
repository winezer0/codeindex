package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestTypeScriptSameLineArgumentsPersist checks that Phase 1–3 retains both call sites.
func TestTypeScriptSameLineArgumentsPersist(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", cfg)
	cols := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.Line != 4 || edge.From == "" || edge.To == "" {
			continue
		}
		if basetypes.ToNodeFromID(edge.From).Name == "input" && basetypes.ToNodeFromID(edge.To).Name == "value" {
			cols[edge.SourceCol] = true
		}
	}
	if !cols[3] || !cols[16] || len(cols) != 2 {
		t.Fatalf("persisted same-line arg_of columns = %v, want 3 and 16", cols)
	}
}
