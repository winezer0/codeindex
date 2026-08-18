package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func mutationContext(ctx context.Context) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	return ctx.Err()
}

func (g *Graph) AddNodeContext(ctx context.Context, n *basetypes.Node) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.addNode(n)
	return mutationContext(ctx)
}

func (g *Graph) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.addBatch(nodes, edges)
	return mutationContext(ctx)
}

func (g *Graph) AddEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.addEdge(e)
	return mutationContext(ctx)
}

func (g *Graph) SetEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, origin string) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	changed := g.setEdgeProvenance(e, origin)
	return changed, mutationContext(ctx)
}

func (g *Graph) PersistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.persistEdgeAttributes(e)
	return mutationContext(ctx)
}

func (g *Graph) ReindexEdgeContext(ctx context.Context, e *basetypes.Edge, oldTo string) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.reindexEdge(e, oldTo)
	return mutationContext(ctx)
}

func (g *Graph) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.reindexEdgeByKey(e, oldKey)
	return mutationContext(ctx)
}

func (g *Graph) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.reindexEdges(batch)
	return mutationContext(ctx)
}

func (g *Graph) SetEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	changed := g.setEdgeProvenanceBatch(batch)
	return changed, mutationContext(ctx)
}

func (g *Graph) RemoveEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	removed := g.removeEdge(from, to, kind)
	return removed, mutationContext(ctx)
}

func (g *Graph) EvictFileContext(ctx context.Context, filePath string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges := g.evictFile(filePath)
	return nodes, edges, mutationContext(ctx)
}

func (g *Graph) EvictRepoContext(ctx context.Context, repoPrefix string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges := g.evictRepo(repoPrefix)
	return nodes, edges, mutationContext(ctx)
}
