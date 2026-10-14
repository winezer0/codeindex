package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestPHPSwitchExitFactsPersist checks call targets after terminal switch arms.
func TestPHPSwitchExitFactsPersist(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/php", cfg)
	want := map[int]string{91: "switchReturnExit", 92: "switchReturnExit", 94: "switchReturnExit", 101: "switchThrowExit", 102: "switchThrowExit", 104: "switchThrowExit"}
	owners := map[string]string{}
	for _, name := range []string{"switchReturnExit", "switchThrowExit"} {
		owners[name] = requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: name, kind: basetypes.KindFunction}).ID
	}
	aSink := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "sink", kind: basetypes.KindMethod, typeName: "A"})
	paramOwner := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeParamOf && edge.To == aSink.ID {
			paramOwner[edge.From] = true
		}
	}
	counts := map[int]map[basetypes.EdgeKind]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.php" {
			continue
		}
		ownerName, ok := want[edge.Line]
		if !ok || edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if counts[edge.Line] == nil {
			counts[edge.Line] = map[basetypes.EdgeKind]int{}
		}
		if edge.Kind == basetypes.EdgeCalls {
			if target.Name != "sink" && target.Method != "sink" {
				continue
			}
			counts[edge.Line][edge.Kind]++
			if edge.SourceCol <= 0 || target.TypeName != "A" || !target.IsResolved {
				t.Errorf("line %d: target/site=%#v target=%#v, want resolved A.sink", edge.Line, edge, target)
			}
			if edge.From != owners[ownerName] || edge.Meta[basetypes.MetaReceiverType] != "A" {
				t.Errorf("line %d: call owner/receiver=%#v", edge.Line, edge)
			}
		} else if paramOwner[edge.To] {
			counts[edge.Line][edge.Kind]++
			if edge.Meta[basetypes.MetaArgIndex] != 1 || edge.SourceCol <= 0 {
				t.Errorf("line %d: argument slot/site=%#v, want slot 1", edge.Line, edge)
			}
		}
	}
	for line := range want {
		if counts[line][basetypes.EdgeCalls] != 1 || counts[line][basetypes.EdgeArgOf] != 1 {
			t.Errorf("line %d: calls/arg_of=%d/%d, want 1/1", line, counts[line][basetypes.EdgeCalls], counts[line][basetypes.EdgeArgOf])
		}
	}
}
