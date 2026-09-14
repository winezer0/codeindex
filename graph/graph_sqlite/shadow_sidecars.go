package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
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
	if len(snapshot.ConstantValues) == 0 && len(snapshot.RefFacts) == 0 {
		return nil
	}
	if err := s.ensureScopedModeTransitionContext(ctx, s.shadowTx); err != nil {
		return s.shadowSidecarError(err)
	}
	if s.shadowUnscoped {
		return s.shadowSidecarError(fmt.Errorf("cannot mix scoped sidecars with unscoped shadow facts"))
	}
	canonical, err := canonicalizeShadowSidecars(snapshot)
	if err != nil {
		return s.shadowSidecarError(err)
	}
	if err := validateShadowSidecarScopesContext(ctx, s.shadowTx, canonical); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowConstants(ctx, s.shadowTx, canonical.ConstantValues); err != nil {
		return s.shadowSidecarError(err)
	}
	if err := insertShadowRefs(ctx, s.shadowTx, canonical.RefFacts); err != nil {
		return s.shadowSidecarError(err)
	}
	s.shadowScoped = true
	return nil
}

// canonicalizeShadowSidecars normalizes file identities without mutating the caller's snapshot.
func canonicalizeShadowSidecars(snapshot graph_store.SidecarSnapshot) (graph_store.SidecarSnapshot, error) {
	result := graph_store.SidecarSnapshot{
		ConstantValues: append([]graph_store.ConstantValueRow(nil), snapshot.ConstantValues...),
		RefFacts:       append([]graph_store.RefFact(nil), snapshot.RefFacts...),
	}
	for i := range result.ConstantValues {
		path, err := scope.NormalizeRepositoryPath(result.ConstantValues[i].FilePath)
		if err != nil {
			return graph_store.SidecarSnapshot{}, fmt.Errorf("constant value file path: %w", err)
		}
		result.ConstantValues[i].FilePath = path
	}
	for i := range result.RefFacts {
		path, err := scope.NormalizeRepositoryPath(result.RefFacts[i].FilePath)
		if err != nil {
			return graph_store.SidecarSnapshot{}, fmt.Errorf("reference fact file path: %w", err)
		}
		result.RefFacts[i].FilePath = path
	}
	return result, nil
}

// validateShadowSidecarScopesContext verifies every sidecar row against the transaction's scope registry.
func validateShadowSidecarScopesContext(ctx context.Context, tx *sql.Tx, snapshot graph_store.SidecarSnapshot) error {
	registered := make(map[string]sidecarScopeIdentity)
	for _, row := range snapshot.ConstantValues {
		if err := validateShadowSidecarScopeContext(ctx, tx, registered, row.ScopeID, row.WorkspaceID, row.RepoPrefix); err != nil {
			return fmt.Errorf("constant value: %w", err)
		}
	}
	for _, row := range snapshot.RefFacts {
		if err := validateShadowSidecarScopeContext(ctx, tx, registered, row.ScopeID, row.WorkspaceID, row.RepoPrefix); err != nil {
			return fmt.Errorf("reference fact: %w", err)
		}
	}
	return nil
}

// sidecarScopeIdentity contains the dimensions represented by sidecar rows.
type sidecarScopeIdentity struct {
	workspaceID string
	repoPrefix  string
}

// validateShadowSidecarScopeContext validates one sidecar scope tuple.
func validateShadowSidecarScopeContext(ctx context.Context, tx *sql.Tx, registered map[string]sidecarScopeIdentity, scopeID, workspaceID, repoPrefix string) error {
	if scopeID == "" {
		return fmt.Errorf("scope ID is required")
	}
	identity, ok := registered[scopeID]
	if !ok {
		if err := tx.QueryRowContext(ctx, `SELECT workspace_id, repo_prefix FROM code_scopes WHERE scope_id=?`, scopeID).Scan(&identity.workspaceID, &identity.repoPrefix); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("scope %q is not registered", scopeID)
			}
			return err
		}
		registered[scopeID] = identity
	}
	if workspaceID != identity.workspaceID || repoPrefix != identity.repoPrefix {
		return fmt.Errorf("scope %q identity tuple does not match its registry", scopeID)
	}
	return nil
}

// shadowSidecarError records a staged sidecar failure for transaction rollback.
func (s *Store) shadowSidecarError(err error) error {
	err = backendErr("shadow_sidecars", err)
	s.shadowErr = err
	return err
}

// insertShadowConstants writes canonical constant sidecars to the shadow transaction.
func insertShadowConstants(ctx context.Context, tx *sql.Tx, rows []graph_store.ConstantValueRow) error {
	return insertShadowRows(ctx, tx, "constant_values", "scope_id, node_id, workspace_id, repo_prefix, file_path, value", rows, func(row graph_store.ConstantValueRow) []any {
		return []any{row.ScopeID, row.NodeID, row.WorkspaceID, row.RepoPrefix, row.FilePath, row.Value}
	})
}

// insertShadowRefs writes canonical reference sidecars to the shadow transaction.
func insertShadowRefs(ctx context.Context, tx *sql.Tx, rows []graph_store.RefFact) error {
	return insertShadowRows(ctx, tx, "ref_facts", "workspace_id, scope_id, repo_prefix, from_id, to_id, kind, ref_name, line, origin, candidates, file_path, lang", rows, func(row graph_store.RefFact) []any {
		return []any{row.WorkspaceID, row.ScopeID, row.RepoPrefix, row.FromID, row.ToID, row.Kind, row.RefName, row.Line, row.Origin, encodeCandidates(row.Candidates), row.FilePath, row.Lang}
	})
}

const shadowSidecarChunk = 70

// insertShadowRows inserts one bounded sidecar batch sequence.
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
