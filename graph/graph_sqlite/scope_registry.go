package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func (s *Store) RegisterScopeContext(ctx context.Context, value scope.CodeScope) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if value.ScopeID == "" {
		return fmt.Errorf("scope ID is required")
	}
	if err := scope.ValidateCodeScope(value); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	err := s.writeGraph(ctx, func(tx *sql.Tx) (bool, error) {
		if err := s.ensureScopedModeTransitionContext(ctx, tx); err != nil {
			return false, err
		}
		return true, registerScopeContextWithExecutor(ctx, tx, value)
	})
	if err != nil {
		return err
	}
	s.scopedMode.Store(true)
	return nil
}

// ensureScopedModeTransitionContext rejects a scoped transition after unscoped facts exist.
func (s *Store) ensureScopedModeTransitionContext(ctx context.Context, exec scopeSQLExecutor) error {
	if s.scopedMode.Load() {
		return nil
	}
	if s.unscopedMode.Load() {
		return fmt.Errorf("cannot enable scoped mode after unscoped graph writes; create a new store")
	}
	var hasScopes, hasData bool
	if err := exec.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM code_scopes)`).Scan(&hasScopes); err != nil {
		return err
	}
	if hasScopes {
		return nil
	}
	if err := exec.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM nodes) OR EXISTS(SELECT 1 FROM edges) OR
		EXISTS(SELECT 1 FROM file_mtimes) OR
		EXISTS(SELECT 1 FROM constant_values) OR EXISTS(SELECT 1 FROM import_bindings) OR
			EXISTS(SELECT 1 FROM import_binding_unit_candidates)`).Scan(&hasData); err != nil {
		return err
	}
	if hasData {
		return fmt.Errorf("cannot enable scoped mode after unscoped graph writes; create a new store")
	}
	return nil
}

// registerNodeScopesTxContext registers all node scopes atomically with their batch.
func (s *Store) registerNodeScopesTxContext(ctx context.Context, tx *sql.Tx, nodes []*basetypes.Node) (bool, error) {
	seen := make(map[string]struct{})
	hasUnscoped := false
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.ScopeID == "" {
			hasUnscoped = true
			continue
		}
		if _, ok := seen[node.ScopeID]; ok {
			continue
		}
		seen[node.ScopeID] = struct{}{}
		if err := s.ensureScopedModeTransitionContext(ctx, tx); err != nil {
			return false, err
		}
		if err := registerScopeContextWithExecutor(ctx, tx, scope.CodeScope{
			WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
			ProjectID: node.ProjectID, ScopeID: node.ScopeID,
		}); err != nil {
			return false, err
		}
	}
	if hasUnscoped && (s.scopedMode.Load() || len(seen) > 0) {
		return false, fmt.Errorf("node scope ID is required once scoped graph writes begin")
	}
	return len(seen) > 0, nil
}

type scopeSQLExecutor interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func registerScopeContextWithExecutor(ctx context.Context, exec scopeSQLExecutor, value scope.CodeScope) error {
	var existingID string
	err := exec.QueryRowContext(ctx, `SELECT scope_id FROM code_scopes WHERE workspace_id=? AND repo_prefix=? AND project_id=?`, value.WorkspaceID, value.RepoPrefix, value.ProjectID).Scan(&existingID)
	if err == nil && existingID != value.ScopeID {
		return fmt.Errorf("scope tuple already registered as %q", existingID)
	}
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	var workspaceID, repoPrefix, projectID string
	err = exec.QueryRowContext(ctx, `SELECT workspace_id, repo_prefix, project_id FROM code_scopes WHERE scope_id=?`, value.ScopeID).Scan(&workspaceID, &repoPrefix, &projectID)
	if err == nil {
		if workspaceID != value.WorkspaceID || repoPrefix != value.RepoPrefix || projectID != value.ProjectID {
			return fmt.Errorf("scope ID %q is registered for another identity tuple", value.ScopeID)
		}
	} else if err != sql.ErrNoRows {
		return err
	}
	_, err = exec.ExecContext(ctx, `INSERT INTO code_scopes(scope_id, workspace_id, repo_prefix, project_id) VALUES(?, ?, ?, ?) ON CONFLICT(scope_id) DO UPDATE SET repo_prefix=CASE WHEN excluded.repo_prefix = '' THEN code_scopes.repo_prefix ELSE excluded.repo_prefix END`, value.ScopeID, value.WorkspaceID, value.RepoPrefix, value.ProjectID)
	return err
}
func (s *Store) GetScopeContext(ctx context.Context, scopeID string) (scope.CodeScope, bool, error) {
	if err := contextErr(ctx); err != nil {
		return scope.CodeScope{}, false, err
	}
	var value scope.CodeScope
	err := s.db.QueryRowContext(ctx, `SELECT scope_id, workspace_id, repo_prefix, project_id FROM code_scopes WHERE scope_id = ?`, scopeID).Scan(&value.ScopeID, &value.WorkspaceID, &value.RepoPrefix, &value.ProjectID)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return scope.CodeScope{}, false, nil
		}
		return scope.CodeScope{}, false, err
	}
	value.IdentityVersion = scope.IdentityVersion
	return value, true, contextErr(ctx)
}
func (s *Store) requireRegisteredScope(scopeID string) (scope.CodeScope, error) {
	return s.requireRegisteredScopeContext(context.Background(), scopeID)
}
func (s *Store) requireRegisteredScopeContext(ctx context.Context, scopeID string) (scope.CodeScope, error) {
	if err := contextErr(ctx); err != nil {
		return scope.CodeScope{}, err
	}
	if scopeID == "" {
		return scope.CodeScope{}, fmt.Errorf("scope ID is required")
	}
	var value scope.CodeScope
	err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT scope_id, workspace_id, repo_prefix, project_id FROM code_scopes WHERE scope_id = ?`, scopeID).Scan(&value.ScopeID, &value.WorkspaceID, &value.RepoPrefix, &value.ProjectID)
	if err == sql.ErrNoRows {
		return scope.CodeScope{}, fmt.Errorf("scope %q is not registered", scopeID)
	}
	if err != nil {
		return scope.CodeScope{}, backendErr("scope_lookup", err)
	}
	value.IdentityVersion = scope.IdentityVersion
	return value, nil
}
func (s *Store) ListScopesContext(ctx context.Context, filter scope.ScopeFilter) ([]scope.CodeScope, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	query := `SELECT scope_id, workspace_id, repo_prefix, project_id FROM code_scopes WHERE 1=1`
	args := make([]any, 0, 4)
	for _, item := range []struct{ column, value string }{{"workspace_id", filter.WorkspaceID}, {"repo_prefix", filter.RepoPrefix}, {"project_id", filter.ProjectID}} {
		if item.value == "" {
			continue
		}
		query += " AND " + item.column + " = ?"
		args = append(args, item.value)
	}
	query += " ORDER BY scope_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]scope.CodeScope, 0)
	for rows.Next() {
		var value scope.CodeScope
		if err := rows.Scan(&value.ScopeID, &value.WorkspaceID, &value.RepoPrefix, &value.ProjectID); err != nil {
			return nil, err
		}
		value.IdentityVersion = scope.IdentityVersion
		result = append(result, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ScopeID < result[j].ScopeID })
	return result, contextErr(ctx)
}
