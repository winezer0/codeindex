package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// Compile-time assertions that the SQLite Store satisfies the optional
// constant-value persistence capability. A KindConstant node's literal
// value lives in this queryable sidecar (not the gob-encoded Meta blob)
// so the resolver can dereference a const-identifier dispatch name across
// files without an unindexable per-node blob decode.
var (
	_ graph_store.ContextConstantValueWriter = (*Store)(nil)
	_ graph_store.ContextConstantValueReader = (*Store)(nil)
)

// constValueChunk bounds rows per multi-row INSERT (4 params/row; 80 rows
// = 320 host params, well under SQLite's 999 default).
const constValueChunk = 80

// BulkSetConstantValuesContext persists constant values for one repo prefix in a
// single transaction, chunked under the host-parameter limit. Idempotent
// on the node_id primary key. Empty input is a no-op.
func (s *Store) BulkSetConstantValuesContext(ctx context.Context, repoPrefix string, rows []graph_store.ConstantValueRow) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("constant_values_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	for start := 0; start < len(rows); start += constValueChunk {
		end := start + constValueChunk
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		args := make([]any, 0, len(batch)*4)
		stmt := make([]byte, 0, 96+len(batch)*16)
		stmt = append(stmt, "INSERT OR REPLACE INTO constant_values (node_id, repo_prefix, file_path, value) VALUES "...)
		for i, r := range batch {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?, ?, ?, ?)"...)
			args = append(args, r.NodeID, repoPrefix, r.FilePath, r.Value)
		}
		if _, err := tx.ExecContext(ctx, string(stmt), args...); err != nil {
			return backendErr("constant_values_upsert", err)
		}
	}
	return backendErr("constant_values_commit", tx.Commit())
}

// DeleteConstantValuesByFilesContext drops all constant values sourced in the
// supplied files for one repo prefix, chunked into `file_path IN (…)`
// DELETEs. Empty input is a no-op.
func (s *Store) DeleteConstantValuesByFilesContext(ctx context.Context, repoPrefix string, files []string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("constant_values_delete_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	for start := 0; start < len(files); start += constValueChunk {
		end := start + constValueChunk
		if end > len(files) {
			end = len(files)
		}
		chunk := files[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, repoPrefix)
		stmt := make([]byte, 0, 64+len(chunk)*2)
		stmt = append(stmt, "DELETE FROM constant_values WHERE repo_prefix = ? AND file_path IN ("...)
		for i, f := range chunk {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, '?')
			args = append(args, f)
		}
		stmt = append(stmt, ')')
		if _, err := tx.ExecContext(ctx, string(stmt), args...); err != nil {
			return backendErr("constant_values_delete", err)
		}
	}
	return backendErr("constant_values_delete_commit", tx.Commit())
}

// ConstantValuesByNodeIDsContext returns the persisted values for the supplied
// node ids (omitting ids with no recorded value). Always non-nil.
func (s *Store) ConstantValuesByNodeIDsContext(ctx context.Context, nodeIDs []string) (map[string]string, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(nodeIDs))
	if len(nodeIDs) == 0 {
		return out, nil
	}
	for start := 0; start < len(nodeIDs); start += constValueChunk {
		end := start + constValueChunk
		if end > len(nodeIDs) {
			end = len(nodeIDs)
		}
		chunk := nodeIDs[start:end]
		args := make([]any, 0, len(chunk))
		stmt := make([]byte, 0, 64+len(chunk)*2)
		stmt = append(stmt, "SELECT node_id, value FROM constant_values WHERE node_id IN ("...)
		for i, id := range chunk {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, '?')
			args = append(args, id)
		}
		stmt = append(stmt, ')')
		rows, err := s.db.QueryContext(ctx, string(stmt), args...)
		if err != nil {
			return nil, backendErr("constant_values_lookup", err)
		}
		for rows.Next() {
			var id, val string
			if err := rows.Scan(&id, &val); err != nil {
				_ = rows.Close()
				return nil, backendErr("constant_values_lookup_scan", err)
			}
			out[id] = val
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, backendErr("constant_values_lookup_rows", err)
		}
		_ = rows.Close()
	}
	return out, contextErr(ctx)
}
