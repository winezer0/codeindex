package graphquery

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestDefaultContextQueryEngineRequiresContextReader(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})

	if _, err := NewContextQueryEngineWithContext(context.Background(), graph); err != nil {
		t.Fatalf("memory graph should implement ContextQueryReader: %v", err)
	}
}

func TestContextQueryEnginePropagatesCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	engine, err := NewContextQueryEngineWithContext(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.QueryContext(ctx, QueryRequest{Starts: []string{"source"}, Direction: DirectionForward}); !errors.Is(err, context.Canceled) {
		t.Fatalf("query error = %v, want context.Canceled", err)
	}
}
