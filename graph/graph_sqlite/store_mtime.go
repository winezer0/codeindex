package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// Compile-time assertions that the SQLite Store satisfies the optional
// per-file mtime persistence capabilities. Lifting this state into the
// same backend the graph lives in means warm restarts read it through
// one persistence surface instead of a second snapshot format.
var (
	_ graph_store.ContextFileMtimeReplacer    = (*Store)(nil)
	_ graph_store.ContextFileMtimeInvalidator = (*Store)(nil)
)

// mtimeChunk bounds how many (scope_id, repo_prefix, file_path, mtime_ns)
// tuples ride in a single multi-row INSERT. SQLite's default compiled-in
// host parameter limit is 999; 240 rows use 960 parameters.
const mtimeChunk = 240

// ReplaceFileMtimes 原子替换仓库的完整文件修改时间快照；空快照不修改已有数据。
func (s *Store) ReplaceFileMtimesContext(ctx context.Context, scopeID string, mtimes map[string]int64) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(mtimes) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("file mtimes: scope ID is required")
	}
	codeScope, err := s.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}
	canonicalMtimes := make(map[string]int64, len(mtimes))
	for path, ns := range mtimes {
		canonicalPath, err := scope.NormalizeRepositoryPath(path)
		if err != nil {
			return err
		}
		canonicalMtimes[canonicalPath] = ns
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("file_mtimes_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_mtimes WHERE scope_id = ?`, scopeID); err != nil {
		return backendErr("file_mtimes_delete", err)
	}
	if err := insertMtimesTx(tx, codeScope, canonicalMtimes); err != nil {
		return backendErr("file_mtimes_insert", err)
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return backendErr("file_mtimes_commit", err)
	}
	return contextErr(ctx)
}

// DeleteFileMtimesContext removes only the freshness rows for the supplied
// files, preserving the rest of the repository ledger.
func (s *Store) DeleteFileMtimesContext(ctx context.Context, scopeID string, files []string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if scopeID == "" {
		return fmt.Errorf("file mtimes: scope ID is required")
	}
	if len(files) == 0 {
		return nil
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	canonical := make([]string, 0, len(files))
	for _, file := range files {
		path, err := scope.NormalizeRepositoryPath(file)
		if err != nil {
			return err
		}
		canonical = append(canonical, path)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("file_mtimes_invalidate_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op
	for _, path := range canonical {
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_mtimes WHERE scope_id = ? AND file_path = ?`, scopeID, path); err != nil {
			return backendErr("file_mtimes_invalidate_delete", err)
		}
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return backendErr("file_mtimes_invalidate_commit", err)
	}
	return contextErr(ctx)
}

// insertMtimesTx writes every (path -> ns) entry for repoPrefix into the
// given transaction with chunked multi-row INSERT OR REPLACE statements,
// each kept under SQLite's host-parameter limit. The caller owns the tx
// lifecycle (Begin/Commit/Rollback) and the write lock.
func insertMtimesTx(tx *sql.Tx, codeScope scope.CodeScope, mtimes map[string]int64) error {
	// Stable ordering is not required for correctness, but iterating the
	// map directly is fine — we only chunk by count.
	type kv struct {
		path string
		ns   int64
	}
	pending := make([]kv, 0, len(mtimes))
	for p, ns := range mtimes {
		canonicalPath, err := scope.NormalizeRepositoryPath(p)
		if err != nil {
			return err
		}
		pending = append(pending, kv{path: canonicalPath, ns: ns})
	}
	for start := 0; start < len(pending); start += mtimeChunk {
		end := min(start+mtimeChunk, len(pending))
		batch := pending[start:end]
		// Build a multi-row INSERT OR REPLACE: (?, ?, ?), (?, ?, ?), ...
		args := make([]any, 0, len(batch)*4)
		stmt := make([]byte, 0, 64+len(batch)*16)
		stmt = append(stmt, "INSERT OR REPLACE INTO file_mtimes (scope_id, repo_prefix, file_path, mtime_ns) VALUES "...)
		for i, e := range batch {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?, ?, ?, ?)"...)
			args = append(args, codeScope.ScopeID, codeScope.RepoPrefix, e.path, e.ns)
		}
		if _, err := tx.Exec(string(stmt), args...); err != nil {
			return err
		}
	}
	return nil
}

// FileMtimesContext 返回仓库已记录的文件修改时间，用于状态诊断与集成验证。
func (s *Store) FileMtimesContext(ctx context.Context, scopeID string) (map[string]int64, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if scopeID == "" {
		return nil, fmt.Errorf("file mtimes: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT file_path, mtime_ns FROM file_mtimes WHERE scope_id = ?`,
		scopeID,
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

var _ graph_store.ContextFileMtimeReader = (*Store)(nil)
