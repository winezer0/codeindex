package graphquery

import (
	"context"
	"strconv"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func BenchmarkBidirectionalCallPathTracer(b *testing.B) {
	graph := graph_memory.New()
	for i := 0; i < 256; i++ {
		id := "node-" + strconv.Itoa(i)
		graph.AddNode(&basetypes.Node{ID: id, Kind: basetypes.KindFunction})
		if i > 0 {
			graph.AddEdge(&basetypes.Edge{From: "node-" + strconv.Itoa(i-1), To: id, Kind: basetypes.EdgeCalls})
		}
	}
	tracer := NewContextCallPathTracer(graph)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := tracer.Trace(context.Background(), "node-0", "node-255", CallPathPolicy{MaxDepth: 256, MaxPaths: 1, ScanBudget: 1000})
		if err != nil || len(result.Paths) != 1 {
			b.Fatalf("Trace() = %+v, %v", result, err)
		}
	}
}
