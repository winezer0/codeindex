package indexer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// assertPythonArgumentShapes keeps unknown argument slots off concrete parameter nodes.
func assertPythonArgumentShapes(t *testing.T, store graph_store.Store) {
	t.Helper()
	var got []string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.SourceFile != "argument_shapes.py" || edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		source, target := basetypes.ToNodeFromID(edge.From), basetypes.ToNodeFromID(edge.To)
		owner := "run_shapes"
		if edge.Line == 8 {
			owner = "forward_shapes"
		}
		if edge.Line == 12 {
			owner = "run_keywords"
		}
		if edge.SourceCol != 5 || basetypes.ToNodeFromID(fmt.Sprint(edge.Meta[basetypes.MetaCallerCallable])).Name != owner {
			t.Errorf("wrong argument owner or position: %+v", edge)
		}
		position := fmt.Sprint(edge.Meta[basetypes.MetaArgIndex])
		if position == "0" && target.NodeKind == basetypes.KindParam && edge.Line != 3 && edge.Line != 12 {
			t.Errorf("unknown argument bound to parameter: %+v", edge)
		}
		if position == "1" && (target.NodeKind != basetypes.KindParam || !target.IsResolved) {
			t.Errorf("known positional argument missing parameter: %+v", edge)
		}
		got = append(got, fmt.Sprintf("%d:%s:%s:%s", edge.Line, source.Name, position, target.Name))
	}
	want := []string{"3:x:0:second", "3:y:0:first", "4:args:0:consume_shapes", "4:y:0:consume_shapes", "5:x:1:first", "5:kwargs:0:consume_shapes", "8:*items:1:first", "8:**options:2:second", "12:x:1:pos", "12:x:0:normal", "12:x:0:named"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("arguments=%v want=%v", got, want)
	}
}
