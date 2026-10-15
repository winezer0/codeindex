package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaInheritedFieldFlow checks persisted same-file inheritance facts.
func TestIndexJavaInheritedFieldFlow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, result := IndexVulnDemoFixture(t, "java-inherited-field", cfg)
	if result.Quality.StageStatuses[basetypes.StageFullValueFlow][basetypes.StageStatusSuccess] != 1 {
		t.Fatalf("FullValueFlow stage statuses = %#v", result.Quality.StageStatuses[basetypes.StageFullValueFlow])
	}
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "x", kind: basetypes.KindField, typeName: "Base"})
	method := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "run", kind: basetypes.KindMethod})
	param := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "v", kind: basetypes.KindParam})
	want := map[basetypes.EdgeKind]map[int]bool{
		basetypes.EdgeReads:  {15: false, 30: false},
		basetypes.EdgeWrites: {15: false},
	}
	argSeen := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Line != 4 {
			continue
		}
		if cols, ok := want[edge.Kind]; ok {
			if _, expected := cols[edge.SourceCol]; expected {
				if cols[edge.SourceCol] || edge.From != method.ID || edge.To != field.ID {
					t.Fatalf("unexpected inherited field edge: %#v", edge)
				}
				cols[edge.SourceCol] = true
			}
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == field.ID && edge.To == param.ID {
			if argSeen || edge.Meta[basetypes.MetaArgIndex] != 1 || edge.Meta[basetypes.MetaCallerCallable] != method.ID {
				t.Fatalf("unexpected inherited field argument: %#v", edge)
			}
			argSeen = true
		}
	}
	for kind, cols := range want {
		for col, seen := range cols {
			if !seen {
				t.Errorf("missing %s at 4:%d", kind, col)
			}
		}
	}
	if !argSeen {
		t.Error("missing inherited field argument")
	}
}
