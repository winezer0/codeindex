package graph_memory

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/parser/basetypes"
)

func TestGraphNormalizesSyntheticLocationsAtWriteBoundary(t *testing.T) {
	graph := New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "external", Kind: basetypes.KindFunction, Name: "Run", ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, FilePath: "."})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "invalid-range", Kind: basetypes.KindFunction, Name: "Range", FilePath: "handler.go", StartLine: 8, EndLine: 3})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: "external", Kind: basetypes.EdgeCalls, SourceFile: `./UNRS::target`, Line: 7})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: "invalid-range", Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: -1})

	node := graph_testutil.Node(t, context.Background(), graph, "external")
	if node == nil || node.FilePath != "" || node.StartLine != 0 {
		t.Fatalf("normalized external node = %#v", node)
	}
	rangeNode := graph_testutil.Node(t, context.Background(), graph, "invalid-range")
	if rangeNode == nil || rangeNode.EndLine != 0 || rangeNode.EndCol != 0 {
		t.Fatalf("normalized invalid range = %#v", rangeNode)
	}
	edges := graph_testutil.OutEdges(t, context.Background(), graph, "caller")
	if len(edges) != 2 {
		t.Fatalf("normalized edges = %#v", edges)
	}
	for _, edge := range edges {
		if edge.SourceFile == `./UNRS::target` || edge.Line < 0 {
			t.Fatalf("invalid edge location = %#v", edge)
		}
	}
}
