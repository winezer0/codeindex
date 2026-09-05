package traverse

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
	if _, err := NewEngine(context.Background(), nil); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatalf("relation query error = %v, want ErrContextReaderUnavailable", err)
	}
}
func TestContextQueryConstructionHonorsCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewEngine(ctx, graph); !errors.Is(err, context.Canceled) {
		t.Fatalf("construction error = %v, want context.Canceled", err)
	}
	if _, err := newContextMethodDispatchProjector(ctx, graph); !errors.Is(err, context.Canceled) {
		t.Fatalf("dispatch construction error = %v, want context.Canceled", err)
	}
}
