package graphquery

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestContextComponentsRejectNilReader(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	if _, err := NewContextChainQueryService(context.Background(), nil, nil); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("chain service error = %v, want ErrContextReaderUnavailable", err)
	}
	if _, err := NewContextQueryEngineWithContext(context.Background(), nil); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("relation query error = %v, want ErrContextReaderUnavailable", err)
	}
}

func TestContextCallPathTracerHonorsCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "target"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewCallPathTracer(NewContextGraphView(graph)).Trace(ctx, "source", "target", CallPathPolicy{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("trace error = %v, want context.Canceled", err)
	}
}

func TestContextQueryConstructionHonorsCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewContextQueryEngineWithContext(ctx, graph); !errors.Is(err, context.Canceled) {
		t.Fatalf("construction error = %v, want context.Canceled", err)
	}
	if _, err := NewContextChainQueryService(ctx, graph, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("chain construction error = %v, want context.Canceled", err)
	}
	if _, err := NewContextDispatchProjector(ctx, graph); !errors.Is(err, context.Canceled) {
		t.Fatalf("dispatch construction error = %v, want context.Canceled", err)
	}
}

func TestRawContextRejectsUnavailableReader(t *testing.T) {
	query := QueryResult{Paths: []Path{{Nodes: []string{"source"}}}}
	if _, err := query.RawContext(context.Background(), nil); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("RawContext() error = %v, want ErrContextReaderUnavailable", err)
	}
}
