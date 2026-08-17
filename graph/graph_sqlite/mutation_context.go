package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func mutationContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func (s *Store) AddNodeContext(ctx context.Context, n *basetypes.Node) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	s.AddNode(n)
	return mutationContext(ctx)
}

func (s *Store) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	s.AddBatch(nodes, edges)
	return mutationContext(ctx)
}

func (s *Store) AddEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	s.AddEdge(e)
	return mutationContext(ctx)
}

func (s *Store) SetEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, origin string) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	changed := s.SetEdgeProvenance(e, origin)
	return changed, mutationContext(ctx)
}

func (s *Store) PersistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	s.PersistEdgeAttributes(e)
	return mutationContext(ctx)
}

func (s *Store) ReindexEdgeContext(ctx context.Context, e *basetypes.Edge, oldTo string) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	s.ReindexEdge(e, oldTo)
	return mutationContext(ctx)
}

func (s *Store) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	s.ReindexEdges(batch)
	return mutationContext(ctx)
}

func (s *Store) SetEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	changed := s.SetEdgeProvenanceBatch(batch)
	return changed, mutationContext(ctx)
}

func (s *Store) RemoveEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	removed := s.RemoveEdge(from, to, kind)
	return removed, mutationContext(ctx)
}

func (s *Store) EvictFileContext(ctx context.Context, filePath string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges := s.EvictFile(filePath)
	return nodes, edges, mutationContext(ctx)
}

func (s *Store) EvictRepoContext(ctx context.Context, repoPrefix string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges := s.EvictRepo(repoPrefix)
	return nodes, edges, mutationContext(ctx)
}
