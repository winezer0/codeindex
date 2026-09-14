package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

var _ graph_store.RepoIndexStateInvalidator = (*Store)(nil)

// SetRepoIndexStateContext upserts freshness metadata for one project scope.
func (s *Store) SetRepoIndexStateContext(ctx context.Context, st graph_store.RepoIndexState) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if st.ScopeID == "" {
		return fmt.Errorf("repo index state: scope ID is required")
	}
	codeScope := scope.CodeScope{WorkspaceID: st.WorkspaceID, RepoPrefix: st.RepoPrefix, ProjectID: st.ProjectID, ScopeID: st.ScopeID}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("repo_index_state_begin", err)
	}
	if err := s.ensureScopedModeTransitionContext(ctx, tx); err != nil {
		_ = tx.Rollback()
		return backendErr("repo_index_state_mode", err)
	}
	if err := registerScopeContextWithExecutor(ctx, tx, codeScope); err != nil {
		_ = tx.Rollback()
		return backendErr("repo_index_state_register", err)
	}
	if err := setRepoIndexStateTxContext(ctx, tx, st); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return backendErr("repo_index_state_commit", err)
	}
	s.scopedMode.Store(true)
	return nil
}

// InvalidateRepoIndexStateContext removes the freshness record after a
// partial file mutation. It prevents a stale full-index fingerprint from
// being mistaken for the current graph.
func (s *Store) InvalidateRepoIndexStateContext(ctx context.Context, scopeID string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if scopeID == "" {
		return fmt.Errorf("repo index state: scope ID is required")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM repo_index_state WHERE scope_id = ?`, scopeID)
	return backendErr("repo_index_state_invalidate", err)
}
func setRepoIndexStateTxContext(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, st graph_store.RepoIndexState) error {
	dirty := 0
	if st.Dirty {
		dirty = 1
	}
	_, err := exec.ExecContext(ctx, `
INSERT OR REPLACE INTO repo_index_state
(scope_id, workspace_id, repo_prefix, project_id, indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, analysis_contract_snapshot)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		st.ScopeID, st.WorkspaceID, st.RepoPrefix, st.ProjectID, st.IndexedSHA, dirty, st.IndexedAt, st.WorkspaceFP,
		st.NodeCount, st.EdgeCount, st.AnalysisContractSnapshot)
	return err
}
func setRepoIndexStateTx(exec interface {
	Exec(query string, args ...any) (sql.Result, error)
}, st graph_store.RepoIndexState) error {
	dirty := 0
	if st.Dirty {
		dirty = 1
	}
	_, err := exec.Exec(`
INSERT OR REPLACE INTO repo_index_state
(scope_id, workspace_id, repo_prefix, project_id, indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, analysis_contract_snapshot)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		st.ScopeID, st.WorkspaceID, st.RepoPrefix, st.ProjectID, st.IndexedSHA, dirty, st.IndexedAt, st.WorkspaceFP,
		st.NodeCount, st.EdgeCount, st.AnalysisContractSnapshot)
	return err
}

// GetRepoIndexStateContext returns the recorded freshness provenance for a scope.
// The bool is false when no row exists yet.
func (s *Store) GetRepoIndexStateContext(ctx context.Context, scopeID string) (graph_store.RepoIndexState, bool, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.RepoIndexState{ScopeID: scopeID}, false, err
	}
	row := s.readQueryer(ctx).QueryRowContext(ctx, `
SELECT scope_id, workspace_id, repo_prefix, project_id, indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, analysis_contract_snapshot
  FROM repo_index_state WHERE scope_id = ?`, scopeID)
	st := graph_store.RepoIndexState{ScopeID: scopeID}
	var dirty int
	err := row.Scan(&st.ScopeID, &st.WorkspaceID, &st.RepoPrefix, &st.ProjectID, &st.IndexedSHA, &dirty, &st.IndexedAt, &st.WorkspaceFP,
		&st.NodeCount, &st.EdgeCount, &st.AnalysisContractSnapshot)
	if err == sql.ErrNoRows {
		return graph_store.RepoIndexState{ScopeID: scopeID}, false, nil
	}
	if err != nil {
		return graph_store.RepoIndexState{ScopeID: scopeID}, false, backendErr("repo_index_state_get", err)
	}
	st.Dirty = dirty != 0
	return st, true, nil
}
