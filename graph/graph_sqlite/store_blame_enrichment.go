package graph_sqlite

import (
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

var (
	_ graphsidecar.BlameWriter = (*Store)(nil)
	_ graphsidecar.BlameReader = (*Store)(nil)
)

const blameChunk = 150

const blameCols = `node_id, scope_id, repo_prefix, commit_sha, email, ts`

func (s *Store) BulkSetBlame(scopeID string, rows []graphsidecar.Blame) error {
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("blame: scope ID is required")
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
	for start := 0; start < len(rows); start += blameChunk {
		end := start + blameChunk
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		args := make([]any, 0, len(batch)*6)
		stmt := make([]byte, 0, 96+len(batch)*16)
		stmt = append(stmt, "INSERT OR REPLACE INTO blame_enrichment ("...)
		stmt = append(stmt, blameCols...)
		stmt = append(stmt, ") VALUES "...)
		for i, e := range batch {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?,?,?,?,?,?)"...)
			args = append(args, e.NodeID, codeScope.ScopeID, codeScope.RepoPrefix, e.Commit, e.Email, e.Timestamp)
		}
		if _, err := tx.Exec(string(stmt), args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteBlame(scopeID string, nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("blame: scope ID is required")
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
	for start := 0; start < len(uniq); start += blameChunk {
		end := start + blameChunk
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 56+len(chunk)*2)
		stmt = append(stmt, "DELETE FROM blame_enrichment WHERE scope_id = ? AND node_id IN ("...)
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

func (s *Store) BlameRows(scopeID string) []graphsidecar.Blame {
	var (
		rows *sql.Rows
		err  error
	)
	if scopeID == "" {
		rows, err = s.db.Query(`SELECT ` + blameCols + ` FROM blame_enrichment`)
	} else {
		rows, err = s.db.Query(`SELECT `+blameCols+` FROM blame_enrichment WHERE scope_id = ?`, scopeID)
	}
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []graphsidecar.Blame
	for rows.Next() {
		var e graphsidecar.Blame
		if err := rows.Scan(&e.NodeID, &e.ScopeID, &e.RepoPrefix, &e.Commit, &e.Email, &e.Timestamp); err != nil {
			return out
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}
