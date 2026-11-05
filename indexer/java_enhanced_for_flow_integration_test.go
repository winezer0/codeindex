package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaEnhancedForFields keeps persisted loop and outer reads separate.
func TestIndexJavaEnhancedForFields(t *testing.T) {
	for _, mode := range []struct {
		name     string
		isolated bool
	}{{"in_process", false}, {"crash_isolated", true}} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.CrashIsolation = mode.isolated
			cfg.ParserOptions = pipeline.FullValueFlowOptions()
			cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
			graph, _, result := IndexVulnDemoFixture(t, "java-enhanced-for-flow", cfg)
			if result.Quality.StageStatuses[basetypes.StageFullValueFlow][basetypes.StageStatusSuccess] != 1 {
				t.Fatalf("FullValueFlow stage statuses = %#v", result.Quality.StageStatuses[basetypes.StageFullValueFlow])
			}
			if result.Quality.StageStatuses[basetypes.StageBaseValueFlow][basetypes.StageStatusSkipped] != 1 {
				t.Fatalf("BaseValueFlow stage statuses = %#v", result.Quality.StageStatuses[basetypes.StageBaseValueFlow])
			}
			boxField := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "x", kind: basetypes.KindField, typeName: "Box"})
			otherField := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "x", kind: basetypes.KindField, typeName: "Other"})
			sinkParam := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "value", kind: basetypes.KindParam})
			run := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: "run", kind: basetypes.KindMethod})
			want := map[int]string{7: "Box", 8: "Other"}
			args := map[int]string{7: boxField.ID, 8: otherField.ID}
			seenArgs := map[int]bool{}
			nodes := map[string]*basetypes.Node{}
			for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
				nodes[node.ID] = node
			}
			edges := graph_testutil.AllEdges(t, t.Context(), graph)
			reads := map[int]*basetypes.Edge{}
			for _, edge := range edges {
				if edge.Kind == basetypes.EdgeReads && edge.To == args[edge.Line] {
					reads[edge.Line] = edge
				}
			}
			for _, edge := range edges {
				if edge != nil && edge.Kind == basetypes.EdgeArgOf && args[edge.Line] != "" {
					value, read := nodes[edge.From], reads[edge.Line]
					if value == nil || read == nil || value.Kind != basetypes.KindLocal || value.StartLine != edge.Line || value.StartCol != read.SourceCol || value.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessRead || value.Meta[basetypes.MetaFieldPath] != "x" || value.Meta[basetypes.MetaCallerCallable] != run.ID {
						t.Fatalf("line %d argument source = %#v, want the exact field read operation", edge.Line, value)
					}
					if seenArgs[edge.Line] || edge.To != sinkParam.ID || edge.Meta[basetypes.MetaArgIndex] != 1 || edge.Meta[basetypes.MetaCallerCallable] != run.ID || edge.SourceCol <= 0 {
						t.Fatalf("line %d argument = %#v, want read value to sink parameter at slot 1", edge.Line, edge)
					}
					seenArgs[edge.Line] = true
				}
				if edge == nil || edge.Kind != basetypes.EdgeReads {
					continue
				}
				if _, ok := want[edge.Line]; !ok {
					continue
				}
				to := basetypes.ToNodeFromID(edge.To)
				if to.Name != "x" || to.TypeName != want[edge.Line] {
					t.Fatalf("line %d field target = %#v, want %s.x", edge.Line, to, want[edge.Line])
				}
				delete(want, edge.Line)
			}
			if len(want) != 0 {
				t.Fatalf("missing persisted field reads: %#v", want)
			}
			if !seenArgs[7] || !seenArgs[8] {
				t.Fatalf("missing persisted arguments: %#v", seenArgs)
			}
		})
	}
}
