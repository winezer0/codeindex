package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestRustBlockScopeFlowSurvivesIndexing checks lexical local identity after persistence.
func TestRustBlockScopeFlowSurvivesIndexing(t *testing.T) {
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
			locals := map[int]string{}
			owner := ""
			for _, node := range testutil.AllNodes(t, t.Context(), graph) {
				if filepath.Base(node.FilePath) != "BlockScope.rs" {
					continue
				}
				if node.Kind == basetypes.KindFunction && node.Name == "scoped_return" {
					owner = node.ID
				}
				if node.Kind == basetypes.KindLocal && node.Name == "value" {
					locals[node.StartLine] = node.ID
				}
			}
			if owner == "" || locals[4] == "" || locals[5] == "" || locals[4] == locals[5] {
				t.Fatalf("owner=%q locals=%v", owner, locals)
			}
			seenReturn, seenInnerArg, seenOuterArg := false, false, false
			for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
				if filepath.Base(edge.SourceFile) != "BlockScope.rs" {
					continue
				}
				switch {
				case edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 7:
					seenReturn = true
					if edge.From != locals[4] {
						t.Errorf("return source=%q, want %q", edge.From, locals[4])
					}
				case edge.Kind == basetypes.EdgeArgOf && edge.Line == 5:
					seenInnerArg = true
					if edge.From != locals[5] {
						t.Errorf("inner argument source=%q, want %q", edge.From, locals[5])
					}
				case edge.Kind == basetypes.EdgeArgOf && edge.Line == 6:
					seenOuterArg = true
					if edge.From != locals[4] {
						t.Errorf("outer argument source=%q, want %q", edge.From, locals[4])
					}
				}
			}
			if !seenReturn || !seenInnerArg || !seenOuterArg {
				t.Fatalf("return=%v inner=%v outer=%v", seenReturn, seenInnerArg, seenOuterArg)
			}
		})
	}
}

// TestRustNestedFunctionFlowKeepsOwnerAfterIndexing checks inner return ownership.
func TestRustNestedFunctionFlowKeepsOwnerAfterIndexing(t *testing.T) {
	cfg := DefaultConfig()
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owners := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "BlockScope.rs" && node.Kind == basetypes.KindFunction && (node.Name == "outer" || node.Name == "inner") {
			owners[node.Name] = node.ID
		}
	}
	if owners["outer"] == "" || owners["inner"] == "" {
		t.Fatalf("owners=%v", owners)
	}
	seenInner := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "BlockScope.rs" || edge.Kind != basetypes.EdgeValueFlow || edge.Line != 11 {
			continue
		}
		if edge.To == owners["outer"] {
			t.Errorf("inner return attributed to outer: %+v", edge)
		}
		if edge.To == owners["inner"] {
			seenInner = true
		}
	}
	if !seenInner {
		t.Fatal("missing inner return flow")
	}
}

// TestRustClosureReturnDoesNotLeakAfterIndexing checks closure boundary facts.
func TestRustClosureReturnDoesNotLeakAfterIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owner := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "BlockScope.rs" && node.Kind == basetypes.KindFunction && node.Name == "closure_owner" {
			owner = node.ID
		}
	}
	if owner == "" {
		t.Fatal("missing closure owner")
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "BlockScope.rs" && edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 16 {
			t.Errorf("closure return attributed to outer: %+v", edge)
		}
	}
}

// TestRustSameLineIndexFactsSurviveIndexing checks indexed read and write owners.
func TestRustSameLineIndexFactsSurviveIndexing(t *testing.T) {
	cfg := DefaultConfig()
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owners := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "BlockScope.rs" && node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
	}
	if owners["first"] == "" || owners["second"] == "" {
		t.Fatalf("owners=%v", owners)
	}
	seen := map[string]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "BlockScope.rs" || (edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites) {
			continue
		}
		to := basetypes.ToNodeFromID(edge.To)
		if to.TypeName != "values[]" || (to.Name != "0" && to.Name != "1") {
			continue
		}
		name := "first"
		if to.Name == "1" {
			name = "second"
		}
		if edge.From != owners[name] {
			t.Errorf("%s index %s from %q, want %q", edge.Kind, to.Name, edge.From, owners[name])
		}
		seen[name+":"+string(edge.Kind)] = true
	}
	for _, name := range []string{"first", "second"} {
		for _, kind := range []basetypes.EdgeKind{basetypes.EdgeReads, basetypes.EdgeWrites} {
			if !seen[name+":"+string(kind)] {
				t.Errorf("missing %s %s", name, kind)
			}
		}
	}
}

// TestRustGlobalIndexDoesNotClaimFunctionAfterIndexing checks top-level facts.
func TestRustGlobalIndexDoesNotClaimFunctionAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "GlobalIndex.rs" || edge.Kind != basetypes.EdgeReads {
			continue
		}
		to := basetypes.ToNodeFromID(edge.To)
		if to.Name == "0" && to.TypeName == "[1, 2][]" {
			t.Errorf("global index assigned to function: %+v", edge)
		}
	}
}
