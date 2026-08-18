package graph_memory

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.MutationWriter = (*Graph)(nil)

func TestMutationWriterHonorsCancellation(t *testing.T) {
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := g.AddNodeContext(ctx, &basetypes.Node{ID: "cancelled"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("AddNodeContext error = %v, want context.Canceled", err)
	}
	if got := graph_store.MustReadNodeCount(context.Background(), g); got != 0 {
		t.Fatalf("cancelled mutation inserted %d nodes", got)
	}
}

func TestMustReadPropagatesCancellation(t *testing.T) {
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	defer func() {
		if got := recover(); !errors.Is(asError(got), context.Canceled) {
			t.Fatalf("panic = %v, want context.Canceled", got)
		}
	}()
	graph_store.MustReadAllNodes(ctx, g)
}

func asError(value any) error {
	err, _ := value.(error)
	return err
}
