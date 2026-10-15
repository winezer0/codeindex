package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestPHPConditionEffectsPersistThroughIndexing checks uncertain receivers after Phase 3.
func TestPHPConditionEffectsPersistThroughIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/php", cfg)
	owners := map[string]string{}
	for _, name := range []string{"matchDefaultFirst", "switchLabelEffect", "switchDefaultFirst"} {
		owners[name] = requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: name, kind: basetypes.KindFunction}).ID
	}
	want := map[int]struct {
		owner string
		col   int
	}{
		62: {owners["matchDefaultFirst"], 20},
		65: {owners["matchDefaultFirst"], 5},
		72: {owners["switchLabelEffect"], 13},
		73: {owners["switchLabelEffect"], 14},
		75: {owners["switchLabelEffect"], 5},
		81: {owners["switchDefaultFirst"], 14},
		84: {owners["switchDefaultFirst"], 5},
	}
	calls := map[int]int{}
	args := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.php" {
			continue
		}
		expected, ok := want[edge.Line]
		if !ok || edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != "sink" && target.Method != "sink" {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls {
			calls[edge.Line]++
			if edge.From != expected.owner || edge.Meta[basetypes.MetaReceiverType] != nil {
				t.Errorf("line %d call owner/receiver=%#v", edge.Line, edge)
			}
		} else {
			args[edge.Line]++
			if edge.Meta[basetypes.MetaArgIndex] != 1 {
				t.Errorf("line %d arg slot=%#v, want 1", edge.Line, edge)
			}
		}
		if edge.SourceCol != expected.col || target.NodeKind != basetypes.KindMethod || target.TypeName != "*" || target.IsResolved {
			t.Errorf("line %d target/site=%#v target=%#v, want unresolved at column %d", edge.Line, edge, target, expected.col)
		}
	}
	for line := range want {
		if calls[line] != 1 || args[line] != 1 {
			t.Errorf("line %d calls/arg_of=%d/%d, want 1/1", line, calls[line], args[line])
		}
	}
}
