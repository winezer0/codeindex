package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ApplyGraphRewriteContext stages changes in isolation and publishes one complete snapshot.
func (g *Graph) ApplyGraphRewriteContext(ctx context.Context, rewrite graph_store.GraphRewrite) error {
	if handled, err := g.tryMetadataGraphRewrite(ctx, rewrite); handled || err != nil {
		return err
	}
	return g.applyDetachedGraphRewrite(ctx, rewrite)
}

func (g *Graph) applyDetachedGraphRewrite(ctx context.Context, rewrite graph_store.GraphRewrite) error {
	clone, err := g.CloneContext(ctx)
	if err != nil {
		return err
	}
	if clone.edgeMutGen.Load() != rewrite.ExpectedRevision {
		return graph_store.ErrGraphRevisionConflict
	}
	existing := make(map[string]*basetypes.Node, len(rewrite.Nodes))
	for _, node := range rewrite.Nodes {
		if node != nil {
			existing[node.ID] = clone.getNode(node.ID)
		}
	}
	if err := graph_store.ValidateGraphRewriteNodes(rewrite.Nodes, existing); err != nil {
		return err
	}
	for _, node := range rewrite.Nodes {
		if err := clone.AddNodeContext(ctx, graph_store.CloneNode(node)); err != nil {
			return err
		}
	}
	if _, err := clone.ApplyEdgeMutationContext(ctx, rewrite.Edges); err != nil {
		return err
	}
	if _, _, err := clone.RemoveNodesByIDContext(ctx, rewrite.RemoveNodeIDs); err != nil {
		return err
	}
	return g.publishSnapshot(ctx, clone, &rewrite.ExpectedRevision)
}
