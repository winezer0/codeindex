package graph_memory

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/parser/basetypes"
)

func TestGraphNormalizesSyntheticLocationsAtWriteBoundary(t *testing.T) {
	graph := New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "external", Kind: basetypes.KindFunction, Name: "Run", Source: basetypes.SourceStd, FilePath: "."})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: "external", Kind: basetypes.EdgeCalls, SourceFile: `./UNRS::target`, Line: 7})

	node := graph_testutil.Node(t, context.Background(), graph, "external")
	if node == nil || node.FilePath != "" || node.StartLine != 0 {
		t.Fatalf("normalized external node = %#v", node)
	}
	edges := graph_testutil.OutEdges(t, context.Background(), graph, "caller")
	if len(edges) != 1 || edges[0].SourceFile != "" || edges[0].Line != 0 {
		t.Fatalf("normalized edge = %#v", edges)
	}
}
