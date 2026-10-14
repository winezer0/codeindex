package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustWrappedReturnsSurviveIndexing checks unary and dereference sources.
func TestRustWrappedReturnsSurviveIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owners := map[string]string{}
	params := map[int]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "negate" || node.Name == "dereference") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "value" && (node.StartLine == 15 || node.StartLine == 16) {
			params[node.StartLine] = node.ID
		}
	}
	if owners["negate"] == "" || owners["dereference"] == "" || params[15] == "" || params[16] == "" {
		t.Fatalf("owners=%v params=%v", owners, params)
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeValueFlow {
			if edge.From == params[15] && edge.To == owners["negate"] {
				seen["negate"] = true
			}
			if edge.From == params[16] && edge.To == owners["dereference"] {
				seen["dereference"] = true
			}
		}
	}
	if !seen["negate"] || !seen["dereference"] {
		t.Fatalf("indexed wrapped returns=%v", seen)
	}
}
