package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaSameLineFullFlow keeps distinct callsite argument facts.
func TestIndexJavaSameLineFullFlow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, result := IndexVulnDemoFixture(t, "java-same-line-flow", cfg)
	if result.Quality.StageStatuses[basetypes.StageFullValueFlow][basetypes.StageStatusSuccess] < 1 {
		t.Fatalf("FullValueFlow stages = %#v", result.Quality.StageStatuses[basetypes.StageFullValueFlow])
	}
	param := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "x", kind: basetypes.KindParam})
	sinkParam := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "v", kind: basetypes.KindParam})
	want := map[int]bool{21: false, 30: false}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.Line != 3 || edge.From != param.ID || edge.To != sinkParam.ID {
			continue
		}
		if _, ok := want[edge.SourceCol]; !ok || want[edge.SourceCol] || edge.Meta[basetypes.MetaArgIndex] != 1 {
			t.Fatalf("unexpected argument occurrence: %#v", edge)
		}
		want[edge.SourceCol] = true
	}
	if !want[21] || !want[30] {
		t.Fatalf("missing parameter flow at callsite columns: %#v", want)
	}
}
