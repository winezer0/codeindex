package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestCSharpSameLineArgumentsSurviveIndexing checks exact argument occurrences.
func TestCSharpSameLineArgumentsSurviveIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", cfg)
	params := map[string]string{}
	owners := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.cs" && node.Kind == basetypes.KindParam && (node.Name == "a" || node.Name == "b") {
			params[node.Name] = node.ID
		}
		// ConfigReaders declares the same names later in this fixture.
		if filepath.Base(node.FilePath) == "SameLine.cs" && node.StartLine == 8 && node.Kind == basetypes.KindMethod && (node.Name == "First" || node.Name == "Second") {
			owners[node.Name] = node.ID
		}
	}
	if params["a"] == "" || params["b"] == "" || owners["First"] == "" || owners["Second"] == "" {
		t.Fatalf("missing parameters=%v owners=%v", params, owners)
	}
	counts := map[string]int{}
	fieldOwners := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "SameLine.cs" && edge.Line == 3 && edge.Kind == basetypes.EdgeArgOf {
			counts[edge.From]++
		}
		if filepath.Base(edge.SourceFile) == "SameLine.cs" && edge.Line == 8 && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) {
			fieldOwners[string(edge.Kind)+"/"+edge.From]++
		}
	}
	if counts[params["a"]] != 2 || counts[params["b"]] != 1 || len(counts) != 2 {
		t.Fatalf("indexed C# argument sources=%v, want a twice and b once", counts)
	}
	if fieldOwners[string(basetypes.EdgeWrites)+"/"+owners["First"]] != 1 || fieldOwners[string(basetypes.EdgeReads)+"/"+owners["Second"]] != 1 || len(fieldOwners) != 2 {
		t.Fatalf("indexed C# field owners=%v", fieldOwners)
	}
}

// TestCSharpInterpolatedReturnSurvivesIndexing checks both interpolation inputs.
func TestCSharpInterpolatedReturnSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", cfg)
	owner := ""
	params := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.cs" || node.StartLine != 11 {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Format" {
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
		if filepath.Base(edge.SourceFile) == "SameLine.cs" && edge.Kind == basetypes.EdgeValueFlow && edge.Line == 11 && edge.To == owner {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] {
		t.Fatalf("indexed interpolation sources=%v", seen)
	}
}

// TestCSharpTupleSignatureSurvivesIndexing checks type constituents in Phase 1–3.
func TestCSharpTupleSignatureSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner, param := "", ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.cs" || node.StartLine != 14 {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Echo" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "pair" {
			param = node.ID
		}
	}
	if owner == "" || param == "" {
		t.Fatalf("missing owner=%q parameter=%q", owner, param)
	}
	refs := map[string]map[string]bool{owner: {}, param: {}}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.cs" || edge.Kind != basetypes.EdgeReferences || edge.Meta[basetypes.MetaRefContext] != basetypes.RefContextType {
			continue
		}
		if refs[edge.From] != nil {
			refs[edge.From][basetypes.ToNodeFromID(edge.To).Name] = true
		}
	}
	for _, id := range []string{owner, param} {
		if !refs[id]["int"] || !refs[id]["string"] {
			t.Fatalf("indexed tuple refs for %s = %v", id, refs[id])
		}
	}
}

// TestCSharpConfigReadOccurrencesSurviveIndexing checks owners and source columns.
func TestCSharpConfigReadOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owners := map[string]string{}
	keyID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node.Kind == basetypes.KindConfigKey && node.Name == "PRE" {
			t.Fatal("computed PRE key was indexed as a literal")
		}
		if node.Kind == basetypes.KindConfigKey && node.Name == "TOKEN" {
			keyID = node.ID
		}
		if filepath.Base(node.FilePath) == "SameLine.cs" && node.StartLine == 16 && node.Kind == basetypes.KindMethod && (node.Name == "First" || node.Name == "Second") {
			owners[node.Name] = node.ID
		}
	}
	if keyID == "" || owners["First"] == "" || owners["Second"] == "" {
		t.Fatalf("missing key=%q owners=%v", keyID, owners)
	}
	counts := map[string]int{}
	columns := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "SameLine.cs" && edge.Kind == basetypes.EdgeReadsConfig && edge.Line == 16 && edge.To == keyID {
			counts[edge.From]++
			columns[edge.SourceCol] = true
		}
	}
	if counts[owners["First"]] != 2 || counts[owners["Second"]] != 1 || len(counts) != 2 || len(columns) != 3 {
		t.Fatalf("indexed config reads=%v columns=%v", counts, columns)
	}
}

// TestCSharpArrayReturnSurvivesIndexing checks both initializer values.
func TestCSharpArrayReturnSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", cfg)
	owner, params := "", map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.cs" || node.StartLine != 18 {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Make" {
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
		if filepath.Base(edge.SourceFile) == "SameLine.cs" && edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 18 {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] || len(seen) != 2 {
		t.Fatalf("indexed array return sources=%v", seen)
	}
}
