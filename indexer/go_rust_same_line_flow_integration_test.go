package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestGoRustSameLineArgumentsSurviveIndexing checks exact call occurrences.
func TestGoRustSameLineArgumentsSurviveIndexing(t *testing.T) {
	for _, test := range []struct {
		name string
		file string
		line int
	}{{"go-flow", "SameLine.go", 4}, {"rust-flow", "SameLine.rs", 2}} {
		t.Run(test.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = pipeline.FullValueFlowOptions()
			graph, _, _ := IndexVulnDemoFixture(t, test.name, cfg)
			params := map[string]string{}
			for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
				if filepath.Base(node.FilePath) == test.file && node.Kind == basetypes.KindParam && (node.Name == "a" || node.Name == "b") {
					params[node.Name] = node.ID
				}
			}
			if params["a"] == "" || params["b"] == "" {
				t.Fatalf("missing parameters: %v", params)
			}
			counts := map[string]int{}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if filepath.Base(edge.SourceFile) == test.file && edge.Line == test.line && edge.Kind == basetypes.EdgeArgOf {
					counts[edge.From]++
				}
			}
			if counts[params["a"]] != 2 || counts[params["b"]] != 1 || len(counts) != 2 {
				t.Fatalf("indexed argument sources=%v, want a twice and b once", counts)
			}
		})
	}
}

// TestGoSameLineFieldOwnersSurviveIndexing checks AST ownership after Phase 1–3.
func TestGoSameLineFieldOwnersSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	owners := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.go" && node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
	}
	if owners["first"] == "" || owners["second"] == "" {
		t.Fatalf("missing Go owners: %v", owners)
	}
	reads := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.go" || edge.Line != 7 || edge.Kind != basetypes.EdgeReads {
			continue
		}
		if edge.From == owners["first"] {
			reads["first"] = true
		}
		if edge.From == owners["second"] {
			reads["second"] = true
		}
	}
	if !reads["first"] || !reads["second"] {
		t.Fatalf("indexed same-line field owners=%v", reads)
	}
}

// TestRustSameLineFieldOwnersSurviveIndexing checks local type and owner identity.
func TestRustSameLineFieldOwnersSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners, fields := map[string]string{}, map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "value" && (node.TypeName == "Alpha" || node.TypeName == "Beta") {
			fields[node.TypeName] = node.ID
		}
	}
	if len(owners) != 2 || len(fields) != 2 {
		t.Fatalf("owners=%v fields=%v", owners, fields)
	}
	reads := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.rs" || edge.Line != 5 || edge.Kind != basetypes.EdgeReads {
			continue
		}
		if edge.From == owners["first"] && edge.To == fields["Alpha"] {
			reads["first"] = true
		}
		if edge.From == owners["second"] && edge.To == fields["Beta"] {
			reads["second"] = true
		}
	}
	if !reads["first"] || !reads["second"] {
		t.Fatalf("indexed Rust field reads=%v", reads)
	}
}

// TestRustSameLineMethodCallsSurviveIndexing checks scoped method targets.
func TestRustSameLineMethodCallsSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owners, targets := map[string]string{}, map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "first_call" || node.Name == "second_call") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "ping" && (node.TypeName == "Alpha" || node.TypeName == "Beta") {
			targets[node.TypeName] = node.ID
		}
	}
	if len(owners) != 2 || len(targets) != 2 {
		t.Fatalf("owners=%v targets=%v", owners, targets)
	}
	calls := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.rs" || edge.Line != 7 || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.From == owners["first_call"] && edge.To == targets["Alpha"] {
			calls["first_call"] = true
		}
		if edge.From == owners["second_call"] && edge.To == targets["Beta"] {
			calls["second_call"] = true
		}
	}
	if !calls["first_call"] || !calls["second_call"] {
		t.Fatalf("indexed Rust method calls=%v", calls)
	}
}

// TestGoTemporalEnvDefaultNameSurvivesIndexing checks dispatch evidence after Phase 1–3.
func TestGoTemporalEnvDefaultNameSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	matched := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TemporalName.go" || edge.Line != 11 || edge.Kind != basetypes.EdgeCalls || edge.Meta[basetypes.MetaTemporalKind] != "activity" {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalName] != "Fallback" || edge.Meta[basetypes.MetaTemporalNameOrigin] != "env_default" {
			t.Fatalf("indexed Temporal name evidence=%v", edge.Meta)
		}
		matched++
	}
	if matched != 1 {
		t.Fatalf("environment-default call occurrences=%d, want 1", matched)
	}
}

// TestGoTemporalHelperNameSurvivesIndexing checks a same-file literal helper.
func TestGoTemporalHelperNameSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TemporalName.go" || edge.Kind != basetypes.EdgeCalls || edge.Meta[basetypes.MetaTemporalKind] != "activity" || edge.Meta[basetypes.MetaTemporalName] != "Daily" {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalNameOrigin] != "var_trace" {
			t.Fatalf("indexed helper name evidence=%v", edge.Meta)
		}
		return
	}
	t.Fatal("missing indexed same-file Temporal helper name")
}

// TestRustMatchReturnAlternativesSurviveIndexing checks both Full-only match arms.
func TestRustMatchReturnAlternativesSurviveIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owner, params := "", map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "pick" {
			owner = node.ID
		}
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeParamOf || edge.To != owner {
			continue
		}
		for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
			if node.ID == edge.From && node.Kind == basetypes.KindParam {
				params[node.Name] = node.ID
			}
		}
	}
	if owner == "" || params["left"] == "" || params["right"] == "" {
		t.Fatalf("owner=%q params=%v", owner, params)
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeValueFlow && edge.To == owner {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] {
		t.Fatalf("indexed match return sources=%v", seen)
	}
}

// TestRustBlockShadowReceiversSurviveIndexing checks lexical field targets.
func TestRustBlockShadowReceiversSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	fields := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.rs" && node.Kind == basetypes.KindField && node.Name == "value" && (node.TypeName == "Alpha" || node.TypeName == "Beta") {
			fields[node.TypeName] = node.ID
		}
	}
	if len(fields) != 2 {
		t.Fatalf("missing Rust fields: %v", fields)
	}
	counts := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.rs" || edge.Line != 10 || edge.Kind != basetypes.EdgeReads {
			continue
		}
		if edge.To == fields["Alpha"] {
			counts["Alpha"]++
		}
		if edge.To == fields["Beta"] {
			counts["Beta"]++
		}
	}
	if counts["Alpha"] != 1 || counts["Beta"] != 1 {
		t.Fatalf("indexed Rust shadow reads=%v", counts)
	}
}

// TestRustTupleSignatureSurvivesIndexing checks primitive and named tuple constituents.
func TestRustTupleSignatureSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owner, param := "", ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" || node.StartLine != 11 {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "echo" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "pair" {
			param = node.ID
		}
	}
	if owner == "" || param == "" {
		t.Fatalf("missing owner=%q param=%q", owner, param)
	}
	refs := map[string]map[string]bool{owner: {}, param: {}}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.rs" || edge.Kind != basetypes.EdgeReferences || edge.Meta[basetypes.MetaRefContext] != basetypes.RefContextType || refs[edge.From] == nil {
			continue
		}
		refs[edge.From][basetypes.ToNodeFromID(edge.To).Name] = true
	}
	for _, id := range []string{owner, param} {
		if !refs[id]["i32"] || !refs[id]["String"] {
			t.Fatalf("indexed tuple refs for %s = %v", id, refs[id])
		}
	}
}

// TestGoCompositeReturnSurvivesIndexing checks keyed values and excludes key names.
func TestGoCompositeReturnSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", cfg)
	owner, params := "", map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.go" || node.StartLine != 9 {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "pair" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindParam && (node.Name == "left" || node.Name == "right") {
			params[node.Name] = node.ID
		}
	}
	if owner == "" || params["left"] == "" || params["right"] == "" {
		t.Fatalf("missing owner=%q params=%v", owner, params)
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "SameLine.go" && edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 9 {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] || len(seen) != 2 {
		t.Fatalf("indexed composite return sources=%v", seen)
	}
}

// TestRustStructShorthandReturnSurvivesIndexing checks both shorthand values.
func TestRustStructShorthandReturnSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", cfg)
	owner, params := "", map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" || node.StartLine != 12 {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "pair" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindParam && (node.Name == "left" || node.Name == "right") {
			params[node.Name] = node.ID
		}
	}
	if owner == "" || params["left"] == "" || params["right"] == "" {
		t.Fatalf("missing owner=%q params=%v", owner, params)
	}
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "SameLine.rs" && edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 12 {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] || len(seen) != 2 {
		t.Fatalf("indexed shorthand return sources=%v", seen)
	}
}
