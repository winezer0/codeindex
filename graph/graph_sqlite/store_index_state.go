package graph_sqlite

import (
	"database/sql"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// SetRepoIndexState upserts the freshness-provenance row for one repo —
// written at the end of every (re)index. One row per pkg_name.
func (s *Store) SetRepoIndexState(st graph_store.RepoIndexState) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	dirty := 0
	if st.Dirty {
		dirty = 1
	}
	_, err := s.db.Exec(`
INSERT OR REPLACE INTO repo_index_state
  (pkg_name, indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, extractor_versions)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		st.PkgName, st.IndexedSHA, dirty, st.IndexedAt, st.WorkspaceFP,
		st.NodeCount, st.EdgeCount, st.ExtractorVersions)
	return err
}

// GetRepoIndexState returns the recorded freshness provenance for a repo.
// The bool is false when no row exists yet (never-indexed / pre-feature).
func (s *Store) GetRepoIndexState(pkgName string) (graph_store.RepoIndexState, bool, error) {
	row := s.db.QueryRow(`
SELECT indexed_sha, dirty, indexed_at, workspace_fp, node_count, edge_count, extractor_versions
  FROM repo_index_state WHERE pkg_name = ?`, pkgName)
	st := graph_store.RepoIndexState{PkgName: pkgName}
	var dirty int
	err := row.Scan(&st.IndexedSHA, &dirty, &st.IndexedAt, &st.WorkspaceFP,
		&st.NodeCount, &st.EdgeCount, &st.ExtractorVersions)
	if err == sql.ErrNoRows {
		return graph_store.RepoIndexState{PkgName: pkgName}, false, nil
	}
	if err != nil {
		return graph_store.RepoIndexState{PkgName: pkgName}, false, err
	}
	st.Dirty = dirty != 0
	return st, true, nil
}
