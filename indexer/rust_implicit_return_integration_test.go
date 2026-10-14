package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustImplicitReturnsSurviveIndexing checks tail expression value flow.
func TestRustImplicitReturnsSurviveIndexing(t *testing.T) {
	fullOnly := pipeline.FullValueFlowOptions()
	fullOnly.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	for _, mode := range []struct {
		name    string
		options pipeline.ExtractOptions
	}{{"default", pipeline.DefaultExtractOptions()}, {"full_only", fullOnly}} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.options
			graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
			owners, params := map[string]string{}, map[string]string{}
			for _, node := range testutil.AllNodes(t, t.Context(), graph) {
				if filepath.Base(node.FilePath) != "TailReturn.rs" {
					continue
				}
				if node.Kind == basetypes.KindFunction {
					owners[node.Name] = node.ID
				}
				if node.Kind == basetypes.KindParam && (node.Name != "value" || node.StartLine == 1) {
					params[node.Name] = node.ID
				}
			}
			if owners["run"] == "" || owners["choose"] == "" || owners["unit"] == "" || params["value"] == "" || params["left"] == "" || params["right"] == "" {
				t.Fatalf("owners=%v params=%v", owners, params)
			}
			seen := map[string]bool{}
			for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
				if filepath.Base(edge.SourceFile) != "TailReturn.rs" || edge.Kind != basetypes.EdgeValueFlow {
					continue
				}
				if edge.To == owners["unit"] {
					t.Errorf("semicolon statement emitted return: %+v", edge)
				}
				if edge.To == owners["run"] && edge.From == params["value"] {
					seen["run"] = true
				}
				if edge.To == owners["choose"] && edge.From == params["left"] {
					seen["left"] = true
				}
				if edge.To == owners["choose"] && edge.From == params["right"] {
					seen["right"] = true
				}
			}
			if !seen["run"] || (mode.name == "full_only" && (!seen["left"] || !seen["right"])) {
				t.Fatalf("tail sources=%v", seen)
			}
		})
	}
}

// TestRustTailBlockKeepsInnerBindingAfterIndexing checks scoped tail evidence.
func TestRustTailBlockKeepsInnerBindingAfterIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owner, outerLocal, innerLocal := "", "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "TailReturn.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "shadowed" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindLocal && node.Name == "value" {
			if node.StartLine == 6 {
				outerLocal = node.ID
			}
			if node.StartLine == 7 {
				innerLocal = node.ID
			}
		}
	}
	if owner == "" || outerLocal == "" || innerLocal == "" {
		t.Fatalf("owner=%q outer=%q inner=%q", owner, outerLocal, innerLocal)
	}
	seen := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TailReturn.rs" || edge.Kind != basetypes.EdgeValueFlow || edge.To != owner {
			continue
		}
		if edge.From == innerLocal {
			seen = true
		} else {
			t.Errorf("unexpected return source=%q", edge.From)
		}
	}
	if !seen {
		t.Fatal("missing inner local return flow")
	}
}
