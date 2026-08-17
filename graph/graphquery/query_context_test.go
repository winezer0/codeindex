package graphquery

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryContextPropagatesReaderCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNode(&basetypes.Node{ID: "target", Kind: basetypes.KindFunction})
	graph.AddEdge(&basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewContextQueryEngine(graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"target"}, Direction: DirectionBidirectional,
		Policy: Policy{MaxDepth: 2, MaxPaths: 1},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("QueryContext error = %v, want context.Canceled", err)
	}
}
