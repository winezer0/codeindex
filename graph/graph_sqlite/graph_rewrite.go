package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

// ApplyGraphRewriteContext commits node updates, edge replacements and removals together.
func (s *Store) ApplyGraphRewriteContext(ctx context.Context, rewrite graph_store.GraphRewrite) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	prepared, err := edgemutation.Prepare(rewrite.Edges)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.projectionRev.Load() != rewrite.ExpectedRevision {
		return graph_store.ErrGraphRevisionConflict
	}
	ids := make([]string, 0, len(rewrite.Nodes))
	for _, node := range rewrite.Nodes {
		if node != nil {
			ids = append(ids, node.ID)
		}
	}
	existing, err := s.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return err
	}
	if err := graph_store.ValidateGraphRewriteNodes(rewrite.Nodes, existing); err != nil {
		return err
	}
	if err := s.validateNodesForWrite(rewrite.Nodes); err != nil {
		return err
	}
	edges := edgemutation.NewEdges(prepared)
	if err := s.validateEdgesForWrite(edges); err != nil {
		return err
	}
	if err := s.validateEdgeEndpointsContext(ctx, rewrite.Nodes, edges); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt := tx.Stmt(s.stmtInsertNode)
	defer stmt.Close()
	for _, node := range rewrite.Nodes {
		if err := s.insertNodeLocked(ctx, stmt, node); err != nil {
			return err
		}
	}
	if _, err := s.applyEdgeMutationTx(ctx, tx, prepared); err != nil {
		return err
	}
	if _, _, err := s.removeNodesTx(ctx, tx, rewrite.RemoveNodeIDs); err != nil {
		return err
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.projectionRev.Add(1)
	return nil
}
