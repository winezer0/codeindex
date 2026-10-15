package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestPHPFullOnlySimpleFlowPersists checks assignment and argument facts after indexing.
func TestPHPFullOnlySimpleFlowPersists(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "php-full-only-simple", cfg)
	var assignment, argument bool
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.php" {
			continue
		}
		from := basetypes.ToNodeFromID(edge.From)
		to := basetypes.ToNodeFromID(edge.To)
		if edge.Kind == basetypes.EdgeValueFlow && edge.Line == 4 && from.Name == "input" && to.Name == "local" {
			assignment = true
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 5 && from.Name == "local" && edge.Meta[basetypes.MetaArgIndex] == 1 && to.Name == "value" {
			argument = true
		}
	}
	if !assignment || !argument {
		t.Errorf("persisted full-only flow: assignment=%v argument=%v", assignment, argument)
	}
}
