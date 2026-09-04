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
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "target", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newContextQueryEngine(graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"target"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2, MaxPaths: 1}},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("QueryContext error = %v, want context.Canceled", err)
	}
}
