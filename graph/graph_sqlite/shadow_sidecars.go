package graph_sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graphsidecar"
)

// SidecarSnapshotContext reads every auxiliary row needed for snapshot replacement.
func (s *Store) SidecarSnapshotContext(ctx context.Context) (graph_store.SidecarSnapshot, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.SidecarSnapshot{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return graph_store.SidecarSnapshot{}, backendErr("shadow_sidecars_begin_read", err)
	}
	defer tx.Rollback() //nolint:errcheck // read transaction
	result := graph_store.SidecarSnapshot{}
	if result.ConstantValues, err = loadConstantsTx(ctx, tx); err != nil {
		return result, err
	}
	if result.RefFacts, err = loadRefFactsTx(ctx, tx); err != nil {
		return result, err
	}
	if result.Churn, err = loadChurnTx(ctx, tx); err != nil {
		return result, err
	}
	if result.Coverage, err = loadCoverageTx(ctx, tx); err != nil {
		return result, err
	}
	if result.Releases, err = loadReleasesTx(ctx, tx); err != nil {
		return result, err
	}
	if result.Blame, err = loadBlameTx(ctx, tx); err != nil {
		return result, err
	}
	return result, contextErr(ctx)
}

func loadConstantsTx(ctx context.Context, tx *sql.Tx) ([]graph_store.ConstantValueRow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT scope_id, node_id, workspace_id, repo_prefix, file_path, value FROM constant_values`)
	if err != nil {
		return nil, backendErr("shadow_sidecars_constants_query", err)
	}
	defer rows.Close()
	result := make([]graph_store.ConstantValueRow, 0)
	for rows.Next() {
		var row graph_store.ConstantValueRow
		if err := rows.Scan(&row.ScopeID, &row.NodeID, &row.WorkspaceID, &row.RepoPrefix, &row.FilePath, &row.Value); err != nil {
			return nil, backendErr("shadow_sidecars_constants_scan", err)
		}
		result = append(result, row)
	}
	return result, backendErr("shadow_sidecars_constants_rows", rows.Err())
}

func loadRefFactsTx(ctx context.Context, tx *sql.Tx) ([]graph_store.RefFact, error) {
	rows, err := tx.QueryContext(ctx, `SELECT workspace_id, scope_id, repo_prefix, from_id, to_id, kind, ref_name, line, origin, candidates, file_path, lang FROM ref_facts`)
	if err != nil {
		return nil, backendErr("shadow_sidecars_refs_query", err)
	}
	defer rows.Close()
	result := make([]graph_store.RefFact, 0)
	for rows.Next() {
		var row graph_store.RefFact
		var candidates string
		if err := rows.Scan(&row.WorkspaceID, &row.ScopeID, &row.RepoPrefix, &row.FromID, &row.ToID, &row.Kind, &row.RefName, &row.Line, &row.Origin, &candidates, &row.FilePath, &row.Lang); err != nil {
			return nil, backendErr("shadow_sidecars_refs_scan", err)
		}
		row.Candidates = decodeCandidates(candidates)
		result = append(result, row)
	}
	return result, backendErr("shadow_sidecars_refs_rows", rows.Err())
}

func loadChurnTx(ctx context.Context, tx *sql.Tx) ([]graphsidecar.Churn, error) {
	rows, err := tx.QueryContext(ctx, `SELECT node_id, scope_id, repo_prefix, commit_count, age_days, churn_rate, last_author, last_commit_at, head_sha, branch, computed_at FROM churn_enrichment`)
	if err != nil {
		return nil, backendErr("shadow_sidecars_churn_query", err)
	}
	defer rows.Close()
	result := make([]graphsidecar.Churn, 0)
	for rows.Next() {
		var row graphsidecar.Churn
		if err := rows.Scan(&row.NodeID, &row.ScopeID, &row.RepoPrefix, &row.CommitCount, &row.AgeDays, &row.ChurnRate, &row.LastAuthor, &row.LastCommitAt, &row.HeadSHA, &row.Branch, &row.ComputedAt); err != nil {
			return nil, backendErr("shadow_sidecars_churn_scan", err)
		}
		result = append(result, row)
	}
	return result, backendErr("shadow_sidecars_churn_rows", rows.Err())
}

func loadCoverageTx(ctx context.Context, tx *sql.Tx) ([]graphsidecar.Coverage, error) {
	rows, err := tx.QueryContext(ctx, `SELECT node_id, scope_id, repo_prefix, coverage_pct, num_stmt, hit FROM coverage_enrichment`)
	if err != nil {
		return nil, backendErr("shadow_sidecars_coverage_query", err)
	}
	defer rows.Close()
	result := make([]graphsidecar.Coverage, 0)
	for rows.Next() {
		var row graphsidecar.Coverage
		if err := rows.Scan(&row.NodeID, &row.ScopeID, &row.RepoPrefix, &row.CoveragePct, &row.NumStmt, &row.Hit); err != nil {
			return nil, backendErr("shadow_sidecars_coverage_scan", err)
		}
		result = append(result, row)
	}
	return result, backendErr("shadow_sidecars_coverage_rows", rows.Err())
}

func loadReleasesTx(ctx context.Context, tx *sql.Tx) ([]graphsidecar.Release, error) {
	rows, err := tx.QueryContext(ctx, `SELECT node_id, scope_id, repo_prefix, added_in FROM release_enrichment`)
	if err != nil {
		return nil, backendErr("shadow_sidecars_release_query", err)
	}
	defer rows.Close()
	result := make([]graphsidecar.Release, 0)
	for rows.Next() {
		var row graphsidecar.Release
		if err := rows.Scan(&row.NodeID, &row.ScopeID, &row.RepoPrefix, &row.AddedIn); err != nil {
			return nil, backendErr("shadow_sidecars_release_scan", err)
		}
		result = append(result, row)
	}
	return result, backendErr("shadow_sidecars_release_rows", rows.Err())
}

func loadBlameTx(ctx context.Context, tx *sql.Tx) ([]graphsidecar.Blame, error) {
	rows, err := tx.QueryContext(ctx, `SELECT node_id, scope_id, repo_prefix, commit_sha, email, ts FROM blame_enrichment`)
	if err != nil {
		return nil, backendErr("shadow_sidecars_blame_query", err)
	}
	defer rows.Close()
	result := make([]graphsidecar.Blame, 0)
	for rows.Next() {
		var row graphsidecar.Blame
		if err := rows.Scan(&row.NodeID, &row.ScopeID, &row.RepoPrefix, &row.Commit, &row.Email, &row.Timestamp); err != nil {
			return nil, backendErr("shadow_sidecars_blame_scan", err)
		}
		result = append(result, row)
	}
	return result, backendErr("shadow_sidecars_blame_rows", rows.Err())
}

// AddShadowSidecarsContext stages all auxiliary rows in the open replacement transaction.
func (s *Store) AddShadowSidecarsContext(ctx context.Context, snapshot graph_store.SidecarSnapshot) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return sql.ErrTxDone
	}
	if err := insertShadowConstants(ctx, s.shadowTx, snapshot.ConstantValues); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowRefs(ctx, s.shadowTx, snapshot.RefFacts); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowChurn(ctx, s.shadowTx, snapshot.Churn); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowCoverage(ctx, s.shadowTx, snapshot.Coverage); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowReleases(ctx, s.shadowTx, snapshot.Releases); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowBlame(ctx, s.shadowTx, snapshot.Blame); err != nil {
		return s.shadowSidecarError(err)
	}
	return nil
}

func (s *Store) shadowSidecarError(err error) error {
	err = backendErr("shadow_sidecars", err)
	s.shadowErr = err
	return err
}

func insertShadowConstants(ctx context.Context, tx *sql.Tx, rows []graph_store.ConstantValueRow) error {
	return insertShadowRows(ctx, tx, "constant_values", "scope_id, node_id, workspace_id, repo_prefix, file_path, value", rows, func(row graph_store.ConstantValueRow) []any {
		return []any{row.ScopeID, row.NodeID, row.WorkspaceID, row.RepoPrefix, row.FilePath, row.Value}
	})
}

func insertShadowRefs(ctx context.Context, tx *sql.Tx, rows []graph_store.RefFact) error {
	return insertShadowRows(ctx, tx, "ref_facts", "workspace_id, scope_id, repo_prefix, from_id, to_id, kind, ref_name, line, origin, candidates, file_path, lang", rows, func(row graph_store.RefFact) []any {
		return []any{row.WorkspaceID, row.ScopeID, row.RepoPrefix, row.FromID, row.ToID, row.Kind, row.RefName, row.Line, row.Origin, encodeCandidates(row.Candidates), row.FilePath, row.Lang}
	})
}

func insertShadowChurn(ctx context.Context, tx *sql.Tx, rows []graphsidecar.Churn) error {
	return insertShadowRows(ctx, tx, "churn_enrichment", "node_id, scope_id, repo_prefix, commit_count, age_days, churn_rate, last_author, last_commit_at, head_sha, branch, computed_at", rows, func(row graphsidecar.Churn) []any {
		return []any{row.NodeID, row.ScopeID, row.RepoPrefix, row.CommitCount, row.AgeDays, row.ChurnRate, row.LastAuthor, row.LastCommitAt, row.HeadSHA, row.Branch, row.ComputedAt}
	})
}

func insertShadowCoverage(ctx context.Context, tx *sql.Tx, rows []graphsidecar.Coverage) error {
	return insertShadowRows(ctx, tx, "coverage_enrichment", "node_id, scope_id, repo_prefix, coverage_pct, num_stmt, hit", rows, func(row graphsidecar.Coverage) []any {
		return []any{row.NodeID, row.ScopeID, row.RepoPrefix, row.CoveragePct, row.NumStmt, row.Hit}
	})
}

func insertShadowReleases(ctx context.Context, tx *sql.Tx, rows []graphsidecar.Release) error {
	return insertShadowRows(ctx, tx, "release_enrichment", "node_id, scope_id, repo_prefix, added_in", rows, func(row graphsidecar.Release) []any {
		return []any{row.NodeID, row.ScopeID, row.RepoPrefix, row.AddedIn}
	})
}

func insertShadowBlame(ctx context.Context, tx *sql.Tx, rows []graphsidecar.Blame) error {
	return insertShadowRows(ctx, tx, "blame_enrichment", "node_id, scope_id, repo_prefix, commit_sha, email, ts", rows, func(row graphsidecar.Blame) []any {
		return []any{row.NodeID, row.ScopeID, row.RepoPrefix, row.Commit, row.Email, row.Timestamp}
	})
}

const shadowSidecarChunk = 70

func insertShadowRows[T any](ctx context.Context, tx *sql.Tx, table, columns string, rows []T, values func(T) []any) error {
	for start := 0; start < len(rows); start += shadowSidecarChunk {
		if err := contextErr(ctx); err != nil {
			return err
		}
		end := start + shadowSidecarChunk
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		args := make([]any, 0, len(batch)*12)
		placeholders := make([]string, 0, len(batch))
		for _, row := range batch {
			rowArgs := values(row)
			args = append(args, rowArgs...)
			placeholders = append(placeholders, "("+strings.TrimRight(strings.Repeat("?,", len(rowArgs)), ",")+")")
		}
		query := "INSERT OR REPLACE INTO " + table + " (" + columns + ") VALUES " + strings.Join(placeholders, ",")
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return nil
}
