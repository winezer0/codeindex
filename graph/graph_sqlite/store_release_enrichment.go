package graph_sqlite

import (
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

var (
	_ graphsidecar.ReleaseWriter = (*Store)(nil)
	_ graphsidecar.ReleaseReader = (*Store)(nil)
)

// releaseChunk bounds rows per multi-row INSERT (4 params/row).
const releaseChunk = 240

const releaseCols = `node_id, scope_id, repo_prefix, added_in`

// BulkSetReleases persists release rows for one repo prefix, chunked.
func (s *Store) BulkSetReleases(scopeID string, rows []graphsidecar.Release) error {
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("release: scope ID is required")
	}
	codeScope, err := s.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	for start := 0; start < len(rows); start += releaseChunk {
		end := start + releaseChunk
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		args := make([]any, 0, len(batch)*4)
		stmt := make([]byte, 0, 96+len(batch)*12)
		stmt = append(stmt, "INSERT OR REPLACE INTO release_enrichment ("...)
		stmt = append(stmt, releaseCols...)
		stmt = append(stmt, ") VALUES "...)
		for i, e := range batch {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?,?,?,?)"...)
			args = append(args, e.NodeID, codeScope.ScopeID, codeScope.RepoPrefix, e.AddedIn)
		}
		if _, err := tx.Exec(string(stmt), args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteReleases drops release rows for the supplied node ids, chunked.
func (s *Store) DeleteReleases(scopeID string, nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("release: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(nodeIDs))
	uniq := make([]string, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	for start := 0; start < len(uniq); start += releaseChunk {
		end := start + releaseChunk
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 56+len(chunk)*2)
		stmt = append(stmt, "DELETE FROM release_enrichment WHERE scope_id = ? AND node_id IN ("...)
		for i, id := range chunk {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, '?')
			args = append(args, id)
		}
		stmt = append(stmt, ')')
		if _, err := tx.Exec(string(stmt), args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReleaseRows returns release rows for repoPrefix; empty → all repos.
func (s *Store) ReleaseRows(scopeID string) []graphsidecar.Release {
	var (
		rows *sql.Rows
		err  error
	)
	if scopeID == "" {
		rows, err = s.db.Query(`SELECT ` + releaseCols + ` FROM release_enrichment`)
	} else {
		rows, err = s.db.Query(`SELECT `+releaseCols+` FROM release_enrichment WHERE scope_id = ?`, scopeID)
	}
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []graphsidecar.Release
	for rows.Next() {
		var e graphsidecar.Release
		if err := rows.Scan(&e.NodeID, &e.ScopeID, &e.RepoPrefix, &e.AddedIn); err != nil {
			return out
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}
