// Package graph_sqlite implements a persistent version of the graph.Store interface backed by SQLite.
// It uses the pure-Go modernc.org/sqlite driver with zero CGO dependency, and shares
// the same conformance test suite as the in-memory store (see internal/graph/storetest).
//
// Hot-path queries are precompiled into prepared statements at Open and released together at Close.
// All write operations are serialized through a single Go-level mutex: SQLite internally serializes writes,
// and the extra lock avoids massive SQLITE_BUSY contention during concurrent multi-writer consistency tests;
// read operations under WAL mode can still execute concurrently without being blocked by the write lock.
//
// Node Meta dictionaries are uniformly serialized to JSON for storage (see meta_json.go);
// empty/nil metadata is stored as NULL, so the empty-metadata case incurs no extra row storage overhead.
//
// EdgeIdentityRevisions is maintained by an in-memory atomic counter: it aligns with the in-memory store's
// monotonic change marker and is used to detect changes in graph provenance information;
// the counter does not need to survive process restarts (the in-memory version resets on each New),
// so it is defined as valid only for the lifetime of the process.
package graph_sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.

// EvictFile evicts all data for a single file: deletes every node in the file and every edge
// touching one of those nodes; returns the counts of removed nodes and edges.
func (s *Store) evictFileContext(ctx context.Context, filePath string) (nodesRemoved, edgesRemoved int, err error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.evictByScopeLocked(ctx, s.stmtSelectFileNodeIDs, s.stmtDeleteNodeByFile, filePath)
}

// EvictRepo evicts all data for a given repository: deletes every node and its edges under
// the repo prefix; returns the removal counts.
func (s *Store) evictRepoContext(ctx context.Context, repository scope.RepositoryScope) (nodesRemoved, edgesRemoved int, err error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	nodesRemoved, edgesRemoved, err = clearRepoDataTxContext(ctx, tx, repository)
	if err != nil {
		_ = tx.Rollback()
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return nodesRemoved, edgesRemoved, contextErr(ctx)
}

// clearRepoDataTx removes all generated repository data while retaining
// user-configured import bindings. It must run inside the caller's
// transaction so graph replacement is all-or-nothing.
func clearRepoDataTxContext(ctx context.Context, tx *sql.Tx, repository scope.RepositoryScope) (nodesRemoved, edgesRemoved int, err error) {
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE workspace_id = ? AND repo_prefix = ?`, repository.WorkspaceID, repository.RepoPrefix).Scan(&nodesRemoved); err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?) OR to_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?)`, repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix).Scan(&edgesRemoved); err != nil {
		return 0, 0, err
	}
	scopeIDs, err := scopeIDsForRepoTxContext(ctx, tx, repository)
	if err != nil {
		return 0, 0, err
	}
	if err := deleteScopeRowsTxContext(ctx, tx, "import_bindings", scopeIDs, "resolution_source <> ?", basetypes.ImportBindingSourceUserConfig); err != nil {
		return 0, 0, err
	}
	for _, table := range []string{"file_mtimes", "constant_values", "ref_facts", "repo_index_state"} {
		if err := deleteScopeRowsTxContext(ctx, tx, table, scopeIDs, ""); err != nil {
			return 0, 0, err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?) OR to_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?)`, repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix); err != nil {
		return 0, 0, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM nodes WHERE workspace_id = ? AND repo_prefix = ?`, repository.WorkspaceID, repository.RepoPrefix); err != nil {
		return 0, 0, err
	}
	if err := deleteCodeScopesTxContext(ctx, tx, scopeIDs); err != nil {
		return 0, 0, err
	}
	return nodesRemoved, edgesRemoved, nil
}
func deleteCodeScopesTxContext(ctx context.Context, tx *sql.Tx, scopeIDs []string) error {
	if len(scopeIDs) == 0 {
		return nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(scopeIDs)), ",")
	args := make([]any, 0, len(scopeIDs)+1)
	for _, id := range scopeIDs {
		args = append(args, id)
	}
	args = append(args, basetypes.ImportBindingSourceUserConfig)
	_, err := tx.ExecContext(ctx, `DELETE FROM code_scopes WHERE scope_id IN (`+placeholders+`) AND NOT EXISTS (SELECT 1 FROM import_bindings WHERE import_bindings.scope_id = code_scopes.scope_id AND import_bindings.resolution_source = ?)`, args...)
	return err
}
func scopeIDsForRepoTxContext(ctx context.Context, tx *sql.Tx, repository scope.RepositoryScope) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT scope_id FROM code_scopes WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT DISTINCT scope_id FROM nodes WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM repo_index_state WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM constant_values WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM import_bindings WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM ref_facts WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''`,
		repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix,
		repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix,
		repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
func deleteScopeRowsTxContext(ctx context.Context, tx *sql.Tx, table string, scopeIDs []string, suffix string, suffixArgs ...any) error {
	if len(scopeIDs) == 0 {
		return nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(scopeIDs)), ",")
	query := `DELETE FROM ` + table + ` WHERE scope_id IN (` + placeholders + `)`
	args := make([]any, 0, len(scopeIDs)+len(suffixArgs))
	for _, id := range scopeIDs {
		args = append(args, id)
	}
	if suffix != "" {
		query += " AND " + suffix
		args = append(args, suffixArgs...)
	}
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

// evictByScopeLocked is the shared file/repo eviction logic: queries all node IDs in scope,
// batch-deletes touching edges, then deletes the nodes. Must hold the write lock.
func (s *Store) evictByScopeLocked(ctx context.Context, selectIDs, deleteNodes *sql.Stmt, scope string) (int, int, error) {
	rows, err := selectIDs.QueryContext(ctx, scope)
	if err != nil {
		return 0, 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, 0, err
	}
	_ = rows.Close()
	if len(ids) == 0 {
		return 0, 0, nil
	}
	// Delete every edge touching one of these nodes. We run a single
	// DELETE per node id to avoid bumping into SQLite's bound-variable
	// limit on big batches; under the write lock this is a
	// straight-line walk.
	var edgesRemoved int
	for _, id := range ids {
		res, err := s.db.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ? OR to_id = ?`, id, id)
		if err != nil {
			return 0, edgesRemoved, err
		}
		if n, err := res.RowsAffected(); err == nil {
			edgesRemoved += int(n)
		} else {
			return 0, edgesRemoved, err
		}
	}
	for _, id := range ids {
		for _, table := range []string{"constant_values"} {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE node_id = ?`, id); err != nil {
				return 0, edgesRemoved, err
			}
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM ref_facts WHERE from_id = ? OR to_id = ?`, id, id); err != nil {
			return 0, edgesRemoved, err
		}
	}
	res, err := deleteNodes.ExecContext(ctx, scope)
	if err != nil {
		return 0, edgesRemoved, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, edgesRemoved, err
	}
	return int(n), edgesRemoved, contextErr(ctx)
}

// -- memory estimation (advisory) ----------------------------------------
// perRowByteEstimate is a deliberately rough per-row byte cost --
