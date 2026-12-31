package graph_sqlite

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// Compile-time assertions that the SQLite Store satisfies the optional
// constant-value persistence capability. A KindConstant node's literal
// value lives in this queryable sidecar (not the encoded Meta blob)
// so the resolver can dereference a const-identifier dispatch name across
// files without an unindexable per-node blob decode.
var (
	_ graph_store.ContextConstantValueWriter = (*Store)(nil)
	_ graph_store.ContextConstantValueReader = (*Store)(nil)
)

// constValueChunk bounds lookup and file-delete parameter lists.
const constValueChunk = 80

// BulkSetConstantValuesContext persists constant values for one scope in a
// single transaction, chunked under the host-parameter limit. Idempotent
// on the (scope_id, node_id) primary key. Rows share the replacement validator; empty input is a no-op.
func (s *Store) BulkSetConstantValuesContext(ctx context.Context, scopeID string, rows []graph_store.ConstantValueRow) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("constant values: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("constant_values_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op
	canonicalRows, err := normalizeConstantsTx(ctx, tx, scopeID, rows)
	if err != nil {
		return err
	}
	if err := insertShadowConstants(ctx, tx, canonicalRows); err != nil {
		return backendErr("constant_values_upsert", err)
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return backendErr("constant_values_commit", err)
	}
	s.projectionRev.Add(1)
	return nil
}

// DeleteConstantValuesByFilesContext drops all constant values sourced in the
// supplied files for one scope, chunked into `file_path IN (…)`
// DELETEs. Empty input is a no-op.
func (s *Store) DeleteConstantValuesByFilesContext(ctx context.Context, scopeID string, files []string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("constant values: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	canonicalFiles := make([]string, len(files))
	for i, file := range files {
		canonical, err := scope.NormalizeRepositoryPath(file)
		if err != nil {
			return err
		}
		canonicalFiles[i] = canonical
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("constant_values_delete_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op
	for start := 0; start < len(canonicalFiles); start += constValueChunk {
		end := start + constValueChunk
		if end > len(canonicalFiles) {
			end = len(canonicalFiles)
		}
		chunk := canonicalFiles[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 64+len(chunk)*2)
		stmt = append(stmt, "DELETE FROM constant_values WHERE scope_id = ? AND file_path IN ("...)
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
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return backendErr("constant_values_delete_commit", err)
	}
	s.projectionRev.Add(1)
	return nil
}

// ConstantValuesByNodeIDsContext returns the persisted values for the supplied
// node ids (omitting ids with no recorded value). Always non-nil.
func (s *Store) ConstantValuesByNodeIDsContext(ctx context.Context, scopeID string, nodeIDs []string) (map[string]string, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(nodeIDs))
	if len(nodeIDs) == 0 {
		return out, nil
	}
	if scopeID == "" {
		return nil, fmt.Errorf("constant values: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return nil, err
	}
	for start := 0; start < len(nodeIDs); start += constValueChunk {
		end := start + constValueChunk
		if end > len(nodeIDs) {
			end = len(nodeIDs)
		}
		chunk := nodeIDs[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 80+len(chunk)*2)
		stmt = append(stmt, "SELECT node_id, value FROM constant_values WHERE scope_id = ? AND node_id IN ("...)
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
