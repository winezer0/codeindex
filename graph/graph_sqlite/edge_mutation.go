package graph_sqlite

import (
	"context"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// applyEdgeMutationContext applies one strict edge mutation in a SQLite transaction.
func (s *Store) applyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	seen := make(map[basetypes.EdgeKey]struct{}, len(mutation.RemoveKeys))
	for _, key := range mutation.RemoveKeys {
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("edge mutation contains duplicate removal key for %q", key.From)
		}
		seen[key] = struct{}{}
	}
	upserts := cloneMutationEdges(mutation.UpsertEdges)
	for _, edge := range upserts {
		if edge == nil {
			return fmt.Errorf("edge mutation contains nil upsert")
		}
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	deleteStmt := tx.Stmt(s.stmtDeleteEdgeByKey)
	for _, key := range mutation.RemoveKeys {
		result, err := deleteStmt.ExecContext(ctx, key.From, key.To, string(key.Kind), key.FilePath, key.Line, key.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
		if err != nil {
			return err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if removed != 1 {
			return fmt.Errorf("edge mutation removal key not found for %q", key.From)
		}
	}
	insertStmt := tx.Stmt(s.stmtInsertEdge)
	for _, edge := range upserts {
		if err := s.insertEdgeLocked(ctx, insertStmt, tx, edge); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// cloneMutationEdges isolates persisted rows from caller-owned edge objects.
func cloneMutationEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	cloned := make([]*basetypes.Edge, len(edges))
	for index, edge := range edges {
		cloned[index] = basetypes.CloneEdge(edge)
	}
	return cloned
}
