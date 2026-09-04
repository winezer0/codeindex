package graph_memory

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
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
	err := g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeMethodDispatchTo})
	if !errors.Is(err, graph_store.ErrProjectionEdgePersistence) {
		t.Fatalf("error = %v", err)
	}
}

// TestMutationContextRejectsProjectionEdgesAcrossWritePaths protects every edge mutation boundary.
func TestMutationContextRejectsProjectionEdgesAcrossWritePaths(t *testing.T) {
	ctx := context.Background()
	projectionKinds := []basetypes.EdgeKind{
		basetypes.EdgeMethodDispatchTo,
		basetypes.EdgeRouteToHandler,
		basetypes.EdgeAccessesField,
		basetypes.EdgeCoveredBy,
	}
	for _, kind := range projectionKinds {
		t.Run(string(kind), func(t *testing.T) {
			edge := &basetypes.Edge{From: "a", To: "b", Kind: kind}
			oldKey := basetypes.EdgeKeyOf(edge)
			for _, test := range []struct {
				name string
				call func(*Graph) error
			}{
				{"add-batch", func(g *Graph) error { return g.AddBatchContext(ctx, nil, []*basetypes.Edge{edge}) }},
				{"set-provenance", func(g *Graph) error {
					_, err := g.SetEdgeProvenanceContext(ctx, edge, basetypes.OriginLSPResolved)
					return err
				}},
				{"persist-attributes", func(g *Graph) error { return g.PersistEdgeAttributesContext(ctx, edge) }},
				{"reindex", func(g *Graph) error { return g.ReindexEdgeByKeyContext(ctx, oldKey, edge) }},
				{"reindex-batch", func(g *Graph) error {
					return g.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{{Edge: edge, OldKey: &oldKey}})
				}},
				{"provenance-batch", func(g *Graph) error {
					_, err := g.SetEdgeProvenanceBatchContext(ctx, []graph_store.EdgeProvenanceUpdate{{Edge: edge}})
					return err
				}},
			} {
				t.Run(test.name, func(t *testing.T) {
					if err := test.call(New()); !errors.Is(err, graph_store.ErrProjectionEdgePersistence) {
						t.Fatalf("error = %v", err)
					}
				})
			}
		})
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
