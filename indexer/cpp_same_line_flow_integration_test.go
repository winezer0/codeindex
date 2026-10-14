package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestCppSameLineFlowSurvivesIndexing checks owners and call occurrences.
func TestCppSameLineFlowSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", cfg)
	owners := map[string]string{}
	paramIDs := map[string]string{}
	closureID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.cpp" {
			continue
		}
		if node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindParam && (node.Name == "a" || node.Name == "b") {
			paramIDs[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindClosure && node.StartLine == 5 {
			closureID = node.ID
		}
	}
	if owners["first"] == "" || owners["second"] == "" || paramIDs["a"] == "" || paramIDs["b"] == "" || closureID == "" {
		t.Fatalf("missing owners=%v params=%v closure=%q", owners, paramIDs, closureID)
	}
	fieldOwners := map[string]int{}
	argSources := map[string]int{}
	closureReturn := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "SameLine.cpp" {
			continue
		}
		if edge.Line == 2 && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) {
			fieldOwners[string(edge.Kind)+"/"+edge.From]++
		}
		if edge.Line == 4 && edge.Kind == basetypes.EdgeArgOf {
			argSources[edge.From]++
		}
		if edge.Line == 5 && edge.Kind == basetypes.EdgeValueFlow && edge.To == closureID {
			closureReturn = true
		}
	}
	if fieldOwners[string(basetypes.EdgeWrites)+"/"+owners["first"]] != 1 || fieldOwners[string(basetypes.EdgeReads)+"/"+owners["second"]] != 1 || len(fieldOwners) != 2 {
		t.Errorf("indexed field owners=%v", fieldOwners)
	}
	if argSources[paramIDs["a"]] != 2 || argSources[paramIDs["b"]] != 1 || len(argSources) != 2 {
		t.Errorf("indexed argument sources=%v", argSources)
	}
	if !closureReturn {
		t.Error("missing indexed lambda return flow")
	}
}

// TestCppDefaultedParameterSurvivesIndexing checks the persisted parameter and argument source.
func TestCppDefaultedParameterSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", cfg)
	paramID := ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.cpp" && node.Kind == basetypes.KindParam && node.Name == "item" && node.StartLine == 6 {
			paramID = node.ID
		}
	}
	if paramID == "" {
		t.Fatal("missing indexed defaulted parameter")
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "SameLine.cpp" && edge.Kind == basetypes.EdgeArgOf && edge.Line == 6 && edge.From == paramID {
			if target := basetypes.ToNodeFromID(edge.To); target.NodeKind == basetypes.KindParam && target.Name == "value" && edge.Meta[basetypes.MetaArgIndex] == 1 {
				return
			}
		}
	}
	t.Fatal("missing indexed argument edge from defaulted parameter")
}

// TestCppAggregateReturnSurvivesIndexing checks both initializer sources.
func TestCppAggregateReturnSurvivesIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", cfg)
	owner, params := "", map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.cpp" || node.StartLine != 7 {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "makePair" {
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
		if filepath.Base(edge.SourceFile) == "SameLine.cpp" && edge.Kind == basetypes.EdgeValueFlow && edge.To == owner && edge.Line == 7 {
			seen[edge.From] = true
		}
	}
	if !seen[params["left"]] || !seen[params["right"]] || len(seen) != 2 {
		t.Fatalf("indexed aggregate sources=%v", seen)
	}
}

// TestCppTemplateParameterNamesSurviveIndexing checks value and type parameter facts.
func TestCppTemplateParameterNamesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	seen := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.cpp" && node.Kind == basetypes.KindGenericParam && node.StartLine == 8 {
			seen[node.Name] = true
			if node.Name == "U" && node.Meta[basetypes.MetaBound] != nil {
				t.Fatalf("qualified value/concept parameter received an unsupported bound: %v", node.Meta)
			}
		}
	}
	if !seen["N"] || !seen["T"] || !seen["U"] || len(seen) != 3 {
		t.Fatalf("indexed template parameters=%v", seen)
	}
}
