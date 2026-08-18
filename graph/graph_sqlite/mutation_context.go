package graph_sqlite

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

func (s *Store) AddNodeContext(ctx context.Context, n *basetypes.Node) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("add_node", s.addNodeContext(ctx, n))
}

func (s *Store) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("add_batch", s.addBatchContext(ctx, nodes, edges))
}

func (s *Store) AddEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("add_edge", s.addEdgeContext(ctx, e))
}

func (s *Store) SetEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, origin string) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	changed, err := s.setEdgeProvenanceContext(ctx, e, origin)
	return changed, backendErr("set_edge_provenance", err)
}

func (s *Store) PersistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("persist_edge_attributes", s.persistEdgeAttributesContext(ctx, e))
}

func (s *Store) ReindexEdgeContext(ctx context.Context, e *basetypes.Edge, oldTo string) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("reindex_edge", s.reindexEdgeContext(ctx, e, oldTo))
}

func (s *Store) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, e *basetypes.Edge) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("reindex_edge_by_key", s.reindexEdgeByKeyContext(ctx, oldKey, e))
}

func (s *Store) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	return backendErr("reindex_edges", s.reindexEdgesContext(ctx, batch))
}

func (s *Store) SetEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, err
	}
	changed, err := s.setEdgeProvenanceBatchContext(ctx, batch)
	return changed, backendErr("set_edge_provenance_batch", err)
}

func (s *Store) RemoveEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	removed, err := s.removeEdgeContext(ctx, from, to, kind)
	return removed, backendErr("remove_edge", err)
}

func (s *Store) EvictFileContext(ctx context.Context, filePath string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges, err := s.evictFileContext(ctx, filePath)
	return nodes, edges, backendErr("evict_file", err)
}

func (s *Store) EvictRepoContext(ctx context.Context, repoPrefix string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	nodes, edges, err := s.evictRepoContext(ctx, repoPrefix)
	return nodes, edges, backendErr("evict_repo", err)
}
