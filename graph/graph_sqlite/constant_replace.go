package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

const constantNodeIdentitySQL = `SELECT kind, scope_id, file_path, workspace_id, repo_prefix FROM nodes WHERE id=?`

// normalizeConstantsTx validates sidecar facts against nodes in the same transaction.
func normalizeConstantsTx(ctx context.Context, tx *sql.Tx, scopeID string, rows []graph_store.ConstantValueRow) ([]graph_store.ConstantValueRow, error) {
	nodes := make(map[string]*basetypes.Node, len(rows))
	for _, row := range rows {
		node := &basetypes.Node{ID: row.NodeID}
		err := tx.QueryRowContext(ctx, constantNodeIdentitySQL, row.NodeID).Scan(&node.Kind, &node.ScopeID, &node.FilePath, &node.WorkspaceID, &node.RepoPrefix)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		nodes[row.NodeID] = node
	}
	return graph_store.NormalizeConstantValues(scopeID, rows, nodes)
}

// ReplaceConstantValuesContext replaces a file's complete constant set in one transaction.
func (s *Store) ReplaceConstantValuesContext(ctx context.Context, scopeID, file string, rows []graph_store.ConstantValueRow) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	file, err := scope.NormalizeRepositoryPath(file)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	canonical, err := normalizeConstantsTx(ctx, tx, scopeID, rows)
	if err != nil {
		return err
	}
	if err := graph_store.ValidateConstantReplacementFile(file, canonical); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM constant_values WHERE scope_id=? AND file_path=?`, scopeID, file); err != nil {
		return err
	}
	if err := insertShadowConstants(ctx, tx, canonical); err != nil {
		return err
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return err
	}
	s.projectionRev.Add(1)
	return nil
}
