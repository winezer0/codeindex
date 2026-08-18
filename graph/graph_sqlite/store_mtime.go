package graph_sqlite

import (
	"context"
	"database/sql"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// Compile-time assertions that the SQLite Store satisfies the optional
// per-file mtime persistence capabilities. Lifting this state into the
// same backend the graph lives in means warm restarts read it through
// one persistence surface instead of a second gob snapshot.
var _ graph_store.ContextFileMtimeReplacer = (*Store)(nil)

// mtimeChunk bounds how many (repo_prefix, file_path, mtime_ns) tuples
// ride in a single multi-row INSERT. SQLite's default compiled-in host
// parameter limit is 999; at 3 params per row that caps a statement at
// 333 rows, so 300 leaves headroom.
const mtimeChunk = 300

// ReplaceFileMtimes 原子替换仓库的完整文件修改时间快照；空快照不修改已有数据。
func (s *Store) ReplaceFileMtimesContext(ctx context.Context, repoPrefix string, mtimes map[string]int64) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(mtimes) == 0 {
		return nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("file_mtimes_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	if _, err := tx.ExecContext(ctx, `DELETE FROM file_mtimes WHERE repo_prefix = ?`, repoPrefix); err != nil {
		return backendErr("file_mtimes_delete", err)
	}
	if err := insertMtimesTx(tx, repoPrefix, mtimes); err != nil {
		return backendErr("file_mtimes_insert", err)
	}

	if err := tx.Commit(); err != nil {
		return backendErr("file_mtimes_commit", err)
	}
	return contextErr(ctx)
}

// insertMtimesTx writes every (path -> ns) entry for repoPrefix into the
// given transaction with chunked multi-row INSERT OR REPLACE statements,
// each kept under SQLite's host-parameter limit. The caller owns the tx
// lifecycle (Begin/Commit/Rollback) and the write lock.
func insertMtimesTx(tx *sql.Tx, repoPrefix string, mtimes map[string]int64) error {
	// Stable ordering is not required for correctness, but iterating the
	// map directly is fine — we only chunk by count.
	type kv struct {
		path string
		ns   int64
	}
	pending := make([]kv, 0, len(mtimes))
	for p, ns := range mtimes {
		pending = append(pending, kv{path: p, ns: ns})
	}

	for start := 0; start < len(pending); start += mtimeChunk {
		end := min(start+mtimeChunk, len(pending))
		batch := pending[start:end]

		// Build a multi-row INSERT OR REPLACE: (?, ?, ?), (?, ?, ?), ...
		args := make([]any, 0, len(batch)*3)
		stmt := make([]byte, 0, 64+len(batch)*16)
		stmt = append(stmt, "INSERT OR REPLACE INTO file_mtimes (repo_prefix, file_path, mtime_ns) VALUES "...)
		for i, e := range batch {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?, ?, ?)"...)
			args = append(args, repoPrefix, e.path, e.ns)
		}
		if _, err := tx.Exec(string(stmt), args...); err != nil {
			return err
		}
	}

	return nil
}

// FileMtimesContext 返回仓库已记录的文件修改时间，用于状态诊断与集成验证。
func (s *Store) FileMtimesContext(ctx context.Context, repoPrefix string) (map[string]int64, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT file_path, mtime_ns FROM file_mtimes WHERE repo_prefix = ?`,
		repoPrefix,
	)
	if err != nil {
		return nil, backendErr("file_mtimes_lookup", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]int64)
	for rows.Next() {
		var path string
		var ns int64
		if err := rows.Scan(&path, &ns); err != nil {
			return nil, backendErr("file_mtimes_lookup_scan", err)
		}
		out[path] = ns
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("file_mtimes_lookup_rows", err)
	}
	return out, contextErr(ctx)
}
