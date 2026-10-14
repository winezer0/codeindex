package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestCSharpSwitchReturnSurvivesIndexing checks arm values without pattern facts.
func TestCSharpSwitchReturnSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", cfg)
	owner := ""
	params := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.cs" || node.StartLine != 19 {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Choose" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindParam {
			params[node.Name] = node.ID
		}
	}
	if owner == "" || params["selector"] == "" || params["left"] == "" || params["right"] == "" {
		t.Fatalf("owner=%q params=%v", owner, params)
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 19 {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] || seen[params["selector"]] || len(seen) != 2 {
		t.Fatalf("indexed switch sources=%v", seen)
	}
}
