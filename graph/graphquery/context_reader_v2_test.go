package graphquery

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestDefaultContextQueryEngineRequiresV2(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})

	if _, err := NewDefaultContextQueryEngine(graph); err != nil {
		t.Fatalf("memory graph should implement ContextReaderV2: %v", err)
	}
	legacy := readerOnlyAdapter{Reader: graph}
	if _, err := NewDefaultContextQueryEngine(legacy); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("legacy reader error = %v, want ErrContextReaderUnavailable", err)
	}
}

func TestContextQueryEnginePropagatesCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	engine, err := NewDefaultContextQueryEngine(graph)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.QueryContext(ctx, QueryRequest{Starts: []string{"source"}, Direction: DirectionForward}); !errors.Is(err, context.Canceled) {
		t.Fatalf("query error = %v, want context.Canceled", err)
	}
}

type readerOnlyAdapter struct {
	graph_store.Reader
}
