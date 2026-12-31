package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// EnsureResolvedTargetAndRetargetEdgeContext atomically inserts a missing
// resolved target and rewrites the edge identity in one SQLite transaction.
func (s *Store) EnsureResolvedTargetAndRetargetEdgeContext(ctx context.Context, node *basetypes.Node, edge *basetypes.Edge) (bool, error) {
	if err := mutationContext(ctx); err != nil {
		return false, err
	}
	if node == nil || edge == nil {
		return false, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	reindex, changed, err := graph_store.PrepareResolvedTarget(node, edge)
	if err != nil {
		return false, err
	}
	if err := s.validateNodesForWrite([]*basetypes.Node{node}); err != nil {
		return false, err
	}
	replacement := edge
	if changed {
		replacement = reindex.Edge
	}
	if err := s.validateEdgeEndpointsContext(ctx, []*basetypes.Node{node}, []*basetypes.Edge{replacement}); err != nil {
		return false, err
	}
	if err := s.validateEdgesForWrite([]*basetypes.Edge{replacement}); err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if node.ScopeID != "" {
		if err := s.ensureScopedModeTransitionContext(ctx, tx); err != nil {
			return false, err
		}
		if err := registerScopeContextWithExecutor(ctx, tx, scope.CodeScope{
			WorkspaceID: node.WorkspaceID,
			RepoPrefix:  node.RepoPrefix,
			ProjectID:   node.ProjectID,
			ScopeID:     node.ScopeID,
		}); err != nil {
			return false, err
		}
	}
	var existing *basetypes.Node
	if graph_store.IsScopedNativeNode(node) {
		existing, err = scanNodeWithoutValueFlowDiagnostics(tx.QueryRowContext(ctx, `SELECT `+storedNodeCols+` FROM nodes WHERE id=?`, node.ID))
	} else {
		var marker int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM nodes WHERE id = ?`, node.ID).Scan(&marker)
	}
	nodeCreated := false
	insertNode := tx.Stmt(s.stmtInsertNode)
	defer insertNode.Close()
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.insertNodesLocked(ctx, tx, insertNode, []*basetypes.Node{node}); err != nil {
			return false, err
		}
		nodeCreated = true
	} else if err != nil {
		return false, err
	} else if err := graph_store.CheckNativeNodeReplacement(existing, node); err != nil {
		return false, err
	}
	if changed {
		oldKey := *reindex.OldKey
		deleteEdge := tx.Stmt(s.stmtDeleteEdgeByKey)
		defer deleteEdge.Close()
		if _, err := deleteEdge.ExecContext(ctx, oldKey.From, oldKey.To, string(oldKey.Kind), oldKey.FilePath, oldKey.Line, oldKey.SourceCol, oldKey.ArgCount, oldKey.Alias, oldKey.RelationIdentity); err != nil {
			return false, err
		}
		insertEdge := tx.Stmt(s.stmtInsertEdge)
		defer insertEdge.Close()
		if err := s.insertEdgeLocked(ctx, insertEdge, tx, replacement); err != nil {
			return false, err
		}
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return false, err
	}
	if changed {
		*edge = *replacement
	}
	if node.ScopeID != "" {
		s.scopedMode.Store(true)
	} else if nodeCreated {
		s.unscopedMode.Store(true)
	}
	if nodeCreated || changed {
		s.projectionRev.Add(1)
	}
	return changed, nil
}
