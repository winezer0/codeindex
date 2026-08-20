package graph_sqlite

import (
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

// Compile-time assertions that the SQLite Store satisfies the optional
// git-churn enrichment sidecar capabilities (change A: enrichment moved
// out of nodes.meta into a typed table so the node hot path stops
// encoding rarely-read data into the meta blob and get_churn_rate reads
// via an index instead of an AllNodes scan).
var (
	_ graphsidecar.ChurnWriter = (*Store)(nil)
	_ graphsidecar.ChurnReader = (*Store)(nil)
)

// churnChunk bounds rows per multi-row INSERT. churn_enrichment has 11
// values per row; 80 rows use 880 parameters under SQLite's 999 default.
const churnChunk = 80

const churnCols = `node_id, scope_id, repo_prefix, commit_count, age_days, churn_rate, last_author, last_commit_at, head_sha, branch, computed_at`

// BulkSetChurn persists every churn row for one repo prefix in a single
// transaction, chunked under the host-parameter limit. Idempotent on
// node_id (INSERT OR REPLACE). Empty input is a no-op.
func (s *Store) BulkSetChurn(scopeID string, rows []graphsidecar.Churn) error {
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("churn: scope ID is required")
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
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	for start := 0; start < len(rows); start += churnChunk {
		end := start + churnChunk
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		args := make([]any, 0, len(batch)*11)
		stmt := make([]byte, 0, 128+len(batch)*24)
		stmt = append(stmt, "INSERT OR REPLACE INTO churn_enrichment ("...)
		stmt = append(stmt, churnCols...)
		stmt = append(stmt, ") VALUES "...)
		for i, e := range batch {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?,?,?,?,?,?,?,?,?,?,?)"...)
			args = append(args, e.NodeID, codeScope.ScopeID, codeScope.RepoPrefix, e.CommitCount, e.AgeDays,
				e.ChurnRate, e.LastAuthor, e.LastCommitAt, e.HeadSHA, e.Branch, e.ComputedAt)
		}
		if _, err := tx.Exec(string(stmt), args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteChurn drops churn rows for the supplied node ids, chunked into
// `node_id IN (?, …)` DELETEs. Empty input is a no-op.
func (s *Store) DeleteChurn(scopeID string, nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("churn: scope ID is required")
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

	for start := 0; start < len(uniq); start += churnChunk {
		end := start + churnChunk
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 48+len(chunk)*2)
		stmt = append(stmt, "DELETE FROM churn_enrichment WHERE scope_id = ? AND node_id IN ("...)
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

// ChurnRows returns every churn row for repoPrefix; an EMPTY repoPrefix
// returns ALL rows across repos. This is an index-only read over the
// (small) enriched set — the whole point of the sidecar, replacing the
// allNodes()+meta-decode scan get_churn_rate used to do.
func (s *Store) ChurnRows(scopeID string) []graphsidecar.Churn {
	var (
		rows *sql.Rows
		err  error
	)
	if scopeID == "" {
		rows, err = s.db.Query(`SELECT ` + churnCols + ` FROM churn_enrichment`)
	} else {
		rows, err = s.db.Query(`SELECT `+churnCols+` FROM churn_enrichment WHERE scope_id = ?`, scopeID)
	}
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []graphsidecar.Churn
	for rows.Next() {
		var e graphsidecar.Churn
		if err := rows.Scan(&e.NodeID, &e.ScopeID, &e.RepoPrefix, &e.CommitCount, &e.AgeDays,
			&e.ChurnRate, &e.LastAuthor, &e.LastCommitAt, &e.HeadSHA, &e.Branch, &e.ComputedAt); err != nil {
			return out
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}
