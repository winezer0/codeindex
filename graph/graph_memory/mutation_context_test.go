package graph_memory

import (
	"context"
	"errors"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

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
	if got := graph_testutil.NodeCount(t, context.Background(), g); got != 0 {
		t.Fatalf("cancelled mutation inserted %d nodes", got)
	}
}

func TestAddEdgeContextRejectsProjectionEdge(t *testing.T) {
	g := New()
	err := g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeDispatchesTo})
	if !errors.Is(err, graph_store.ErrProjectionEdgePersistence) {
		t.Fatalf("error = %v", err)
	}
}

func TestContextReaderPropagatesCancellation(t *testing.T) {
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := g.AllNodesContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("AllNodesContext error = %v, want context.Canceled", err)
	}
}
