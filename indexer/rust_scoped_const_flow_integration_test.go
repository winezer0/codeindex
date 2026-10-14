package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustScopedConstDoesNotAliasLocalAfterIndexing rejects an inferred false flow.
func TestRustScopedConstDoesNotAliasLocalAfterIndexing(t *testing.T) {
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	locals := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "ScopedConst.rs" && node.Kind == basetypes.KindLocal {
			locals[node.Name] = node.ID
		}
	}
	if locals["value"] == "" || locals["copy"] == "" {
		t.Fatalf("locals=%v", locals)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeValueFlow && edge.From == locals["value"] && edge.To == locals["copy"] {
			t.Fatalf("scoped constant aliased local: %+v", edge)
		}
	}
}
