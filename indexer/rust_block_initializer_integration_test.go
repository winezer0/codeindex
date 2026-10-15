package indexer_test

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustBlockInitializerFlowSurvivesIndexing checks evaluation before binding.
func TestRustBlockInitializerFlowSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	locals := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "BlockInit.rs" && node.Kind == basetypes.KindLocal {
			locals[node.Name+"@"+strconv.Itoa(node.StartLine)] = node.ID
		}
	}
	if locals["shadow@3"] == "" || locals["value@3"] == "" || locals["value@7"] == "" || locals["value@8"] == "" {
		t.Fatalf("locals=%v", locals)
	}
	seenBlock, seenPrior := false, false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "BlockInit.rs" {
			continue
		}
		if edge.Kind == basetypes.EdgeValueFlow && edge.Line == 3 && edge.To == locals["value@3"] && edge.From == locals["shadow@3"] {
			seenBlock = true
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 8 {
			seenPrior = true
			if edge.From != locals["value@7"] {
				t.Errorf("initializer argument=%q, want %q", edge.From, locals["value@7"])
			}
		}
	}
	if !seenBlock || !seenPrior {
		t.Fatalf("block=%v prior=%v", seenBlock, seenPrior)
	}
}
