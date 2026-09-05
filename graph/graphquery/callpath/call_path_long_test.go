package callpath

import (
	"context"
	"strconv"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

func TestTracerLongOneSidedSearch(t *testing.T) {
	graph := graph_memory.New()
	for i := 0; i < 256; i++ {
		id := "node-" + strconv.Itoa(i)
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
		if i > 0 {
			graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "node-" + strconv.Itoa(i-1), To: id, Kind: basetypes.EdgeCalls})
		}
	}
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(context.Background(), "node-0", "node-255", CallPathPolicy{Budget: Budget{MaxDepth: 256, MaxPaths: 1, MaxEdges: 1000}})
	if err != nil || len(result.Paths) != 1 || len(result.Paths[0].Edges) != 255 {
		t.Fatalf("Trace() = %+v, %v", result, err)
	}
}
