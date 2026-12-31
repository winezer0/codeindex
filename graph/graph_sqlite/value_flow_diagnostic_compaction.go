package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

var _ graph_store.ValueFlowDiagnosticDetailCompactor = (*Store)(nil)

const compactValueFlowDiagnosticDetailsSQL = `
UPDATE nodes
SET meta = NULLIF(json_remove(meta, '$.value_flow_diagnostics'), '{}'),
    diagnostic_digest = NULL
WHERE workspace_id = ? AND repo_prefix = ?
  AND (diagnostic_digest IS NOT NULL OR json_type(meta, '$.value_flow_diagnostics') IS NOT NULL)`

// CompactValueFlowDiagnosticDetailsContext removes verbose Value Flow
// diagnostic payload references and any inline legacy representation for one
// repository. The node gap-code metadata is kept in the ordinary meta column.
func (s *Store) CompactValueFlowDiagnosticDetailsContext(ctx context.Context, repository scope.RepositoryScope) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	if err := scope.ValidateRepositoryScope(repository); err != nil {
		return 0, err
	}
	if err := s.writeMu.lockContext(ctx); err != nil {
		return 0, err
	}
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, backendErr("compact_value_flow_diagnostics_begin", err)
	}
	result, err := tx.ExecContext(ctx, compactValueFlowDiagnosticDetailsSQL, repository.WorkspaceID, repository.RepoPrefix)
	if err != nil {
		_ = tx.Rollback()
		return 0, backendErr("compact_value_flow_diagnostics_update", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return 0, backendErr("compact_value_flow_diagnostics_rows", err)
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return 0, backendErr("compact_value_flow_diagnostics_commit", err)
	}
	if rows > 0 {
		s.projectionRev.Add(1)
	}
	return int(rows), nil
}
