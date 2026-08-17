package graphquery

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestContextComponentsRejectLegacyReader(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	legacy := readerOnlyAdapter{Reader: graph}
	if _, err := NewContextChainQueryService(legacy, nil); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("chain service error = %v, want ErrContextReaderUnavailable", err)
	}
	if _, err := QueryRelations(context.Background(), legacy, RelationQueryRequest{NodeID: "source"}); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("relation query error = %v, want ErrContextReaderUnavailable", err)
	}
}

func TestContextCallPathTracerHonorsCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	graph.AddNode(&basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "target"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewContextCallPathTracer(graph).Trace(ctx, "source", "target", CallPathPolicy{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("trace error = %v, want context.Canceled", err)
	}
}

func TestContextQueryConstructionHonorsCancellation(t *testing.T) {
	graph := graph_memory.New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewDefaultContextQueryEngineWithContext(ctx, graph); !errors.Is(err, context.Canceled) {
		t.Fatalf("construction error = %v, want context.Canceled", err)
	}
}
