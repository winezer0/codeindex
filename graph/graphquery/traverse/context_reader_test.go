package traverse

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestDefaultContextEngineRequiresContextReader(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	if _, err := NewEngine(context.Background(), graph); err != nil {
		t.Fatalf("memory graph should implement ContextQueryReader: %v", err)
	}
}
func TestContextEnginePropagatesCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	engine, err := NewEngine(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.QueryContext(ctx, QueryRequest{Starts: []string{"source"}, Direction: querypolicy.DirectionForward}); !errors.Is(err, context.Canceled) {
		t.Fatalf("query error = %v, want context.Canceled", err)
	}
}
