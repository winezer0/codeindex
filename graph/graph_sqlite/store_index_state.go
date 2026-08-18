package graph_sqlite

import (
	"context"
	"database/sql"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// SetRepoIndexState upserts the freshness-provenance row for one repo —
// written at the end of every (re)index. One row per repo_prefix.
// SetRepoIndexStateContext upserts repository freshness metadata with cancellation support.
func (s *Store) SetRepoIndexStateContext(ctx context.Context, st graph_store.RepoIndexState) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("repo_index_state_begin", err)
	}
	if err := setRepoIndexStateTxContext(ctx, tx, st); err != nil {
		_ = tx.Rollback()
		return err
	}
	return backendErr("repo_index_state_commit", tx.Commit())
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
(repo_prefix, indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, extractor_versions)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		st.RepoPrefix, st.IndexedSHA, dirty, st.IndexedAt, st.WorkspaceFP,
		st.NodeCount, st.EdgeCount, st.ExtractorVersions)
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
(repo_prefix, indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, extractor_versions)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		st.RepoPrefix, st.IndexedSHA, dirty, st.IndexedAt, st.WorkspaceFP,
		st.NodeCount, st.EdgeCount, st.ExtractorVersions)
	return err
}

// GetRepoIndexState returns the recorded freshness provenance for a repo.
// The bool is false when no row exists yet (never-indexed / pre-feature).
// GetRepoIndexStateContext returns repository freshness metadata with cancellation support.
func (s *Store) GetRepoIndexStateContext(ctx context.Context, repoPrefix string) (graph_store.RepoIndexState, bool, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.RepoIndexState{RepoPrefix: repoPrefix}, false, err
	}
	row := s.db.QueryRowContext(ctx, `
SELECT indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, extractor_versions
  FROM repo_index_state WHERE repo_prefix = ?`, repoPrefix)
	st := graph_store.RepoIndexState{RepoPrefix: repoPrefix}
	var dirty int
	err := row.Scan(&st.IndexedSHA, &dirty, &st.IndexedAt, &st.WorkspaceFP,
		&st.NodeCount, &st.EdgeCount, &st.ExtractorVersions)
	if err == sql.ErrNoRows {
		return graph_store.RepoIndexState{RepoPrefix: repoPrefix}, false, nil
	}
	if err != nil {
		return graph_store.RepoIndexState{RepoPrefix: repoPrefix}, false, backendErr("repo_index_state_get", err)
	}
	st.Dirty = dirty != 0
	return st, true, nil
}
