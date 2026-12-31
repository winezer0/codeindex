package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

const selectEdgeIdentitySQL = `SELECT 1 FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`

// applyEdgeMutationContext applies one strict edge mutation in a SQLite transaction.
func (s *Store) applyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	if err := contextErr(ctx); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	prepared, err := edgemutation.Prepare(mutation)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	if err := contextErr(ctx); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	defer tx.Rollback()
	result, err := s.applyEdgeMutationTx(ctx, tx, prepared)
	if err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	return result, nil
}

// applyEdgeMutationTx reuses strict edge mutation semantics inside a caller-owned transaction.
func (s *Store) applyEdgeMutationTx(ctx context.Context, tx *sql.Tx, prepared basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	oldKeys := edgemutation.OldKeys(prepared)
	for _, key := range oldKeys {
		exists, queryErr := edgeIdentityExists(ctx, tx, key)
		if queryErr != nil {
			return basetypes.EdgeMutationResult{}, queryErr
		}
		if !exists {
			return basetypes.EdgeMutationResult{}, fmt.Errorf("edge mutation old key not found for %q", key.From)
		}
	}
	result := basetypes.EdgeMutationResult{Removed: len(prepared.RemoveKeys), Updated: len(prepared.Replacements)}
	counted := make(map[basetypes.EdgeKey]struct{}, len(prepared.UpsertEdges))
	for _, edge := range prepared.UpsertEdges {
		key := basetypes.EdgeKeyOf(edge)
		if _, duplicate := counted[key]; duplicate {
			continue
		}
		counted[key] = struct{}{}
		exists, queryErr := edgeIdentityExists(ctx, tx, key)
		if queryErr != nil {
			return basetypes.EdgeMutationResult{}, queryErr
		}
		if exists {
			result.Updated++
		} else {
			result.Added++
		}
	}
	deleteStmt := tx.Stmt(s.stmtDeleteEdgeByKey)
	for _, key := range oldKeys {
		if _, err := deleteStmt.ExecContext(ctx, edgeKeyArgs(key)...); err != nil {
			return basetypes.EdgeMutationResult{}, err
		}
	}
	insertStmt := tx.Stmt(s.stmtInsertEdge)
	for _, replacement := range prepared.Replacements {
		if err := s.insertEdgeLocked(ctx, insertStmt, tx, replacement.New); err != nil {
			return basetypes.EdgeMutationResult{}, err
		}
	}
	for _, edge := range prepared.UpsertEdges {
		if err := s.insertEdgeLocked(ctx, insertStmt, tx, edge); err != nil {
			return basetypes.EdgeMutationResult{}, err
		}
	}
	return result, nil
}

func edgeIdentityExists(ctx context.Context, tx *sql.Tx, key basetypes.EdgeKey) (bool, error) {
	var marker int
	err := tx.QueryRowContext(ctx, selectEdgeIdentitySQL, edgeKeyArgs(key)...).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func edgeKeyArgs(key basetypes.EdgeKey) []any {
	return []any{key.From, key.To, string(key.Kind), key.FilePath, key.Line, key.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity}
}
