package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.FileInvalidationWriter = (*Store)(nil)

// InvalidateFilesContext atomically removes generated graph and freshness data
// for several files while retaining user-configured import bindings.
func (s *Store) InvalidateFilesContext(ctx context.Context, codeScope scope.CodeScope, files []string) (int, int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return 0, 0, err
	}
	if _, err := s.requireRegisteredScopeContext(ctx, codeScope.ScopeID); err != nil {
		return 0, 0, err
	}
	paths, err := canonicalSQLiteInvalidationPaths(files)
	if err != nil {
		return 0, 0, err
	}
	if len(paths) == 0 {
		return 0, 0, nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, backendErr("invalidate_files_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	var nodeIDs []string
	for _, path := range paths {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM nodes WHERE scope_id = ? AND project_id = ? AND file_path = ?`, codeScope.ScopeID, codeScope.ProjectID, path)
		if err != nil {
			return 0, 0, backendErr("invalidate_files_select_nodes", err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return 0, 0, backendErr("invalidate_files_scan_nodes", err)
			}
			nodeIDs = append(nodeIDs, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return 0, 0, backendErr("invalidate_files_rows_nodes", err)
		}
		_ = rows.Close()
	}

	var edgesRemoved int
	for _, id := range nodeIDs {
		result, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ? OR to_id = ?`, id, id)
		if err != nil {
			return 0, 0, backendErr("invalidate_files_delete_edges", err)
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return 0, 0, backendErr("invalidate_files_count_edges", err)
		}
		edgesRemoved += int(removed)
		for _, table := range []string{"constant_values", "churn_enrichment", "coverage_enrichment", "release_enrichment", "blame_enrichment"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE node_id = ?`, id); err != nil {
				return 0, 0, backendErr("invalidate_files_delete_sidecar", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ref_facts WHERE from_id = ? OR to_id = ?`, id, id); err != nil {
			return 0, 0, backendErr("invalidate_files_delete_ref_facts", err)
		}
	}
	for _, id := range nodeIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id); err != nil {
			return 0, 0, backendErr("invalidate_files_delete_nodes", err)
		}
	}
	for _, path := range paths {
		if _, err := tx.ExecContext(ctx, `DELETE FROM import_bindings WHERE scope_id = ? AND project_id = ? AND file_path = ? AND resolution_source <> ?`, codeScope.ScopeID, codeScope.ProjectID, path, basetypes.ImportBindingSourceUserConfig); err != nil {
			return 0, 0, backendErr("invalidate_files_delete_bindings", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_mtimes WHERE scope_id = ? AND file_path = ?`, codeScope.ScopeID, path); err != nil {
			return 0, 0, backendErr("invalidate_files_delete_mtimes", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM repo_index_state WHERE scope_id = ?`, codeScope.ScopeID); err != nil {
		return 0, 0, backendErr("invalidate_files_delete_state", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, backendErr("invalidate_files_commit", err)
	}
	s.projectionRev.Add(1)
	return len(nodeIDs), edgesRemoved, contextErr(ctx)
}

func canonicalSQLiteInvalidationPaths(files []string) ([]string, error) {
	seen := make(map[string]struct{}, len(files))
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file == "" {
			continue
		}
		path, err := scope.NormalizeRepositoryPath(file)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	return paths, nil
}
