package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/scope"
)

func (s *Store) RegisterScopeContext(ctx context.Context, value scope.CodeScope) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if value.ScopeID == "" {
		return fmt.Errorf("scope ID is required")
	}
	if value.IdentityVersion == 0 {
		value.IdentityVersion = scope.IdentityVersion
	}
	if err := scope.ValidateCodeScope(value); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := registerScopeContextWithExecutor(ctx, s.db, value); err != nil {
		return err
	}
	s.scopedMode.Store(true)
	return nil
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
	_, err = exec.ExecContext(ctx, `INSERT INTO code_scopes(scope_id, workspace_id, repo_prefix, project_id, identity_version) VALUES(?, ?, ?, ?, ?) ON CONFLICT(scope_id) DO UPDATE SET repo_prefix=CASE WHEN excluded.repo_prefix = '' THEN code_scopes.repo_prefix ELSE excluded.repo_prefix END`, value.ScopeID, value.WorkspaceID, value.RepoPrefix, value.ProjectID, value.IdentityVersion)
	return err
}

func (s *Store) GetScopeContext(ctx context.Context, scopeID string) (scope.CodeScope, bool, error) {
	if err := contextErr(ctx); err != nil {
		return scope.CodeScope{}, false, err
	}
	var value scope.CodeScope
	err := s.db.QueryRowContext(ctx, `SELECT scope_id, workspace_id, repo_prefix, project_id, identity_version FROM code_scopes WHERE scope_id = ?`, scopeID).Scan(&value.ScopeID, &value.WorkspaceID, &value.RepoPrefix, &value.ProjectID, &value.IdentityVersion)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return scope.CodeScope{}, false, nil
		}
		return scope.CodeScope{}, false, err
	}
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
	err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT scope_id, workspace_id, repo_prefix, project_id, identity_version FROM code_scopes WHERE scope_id = ?`, scopeID).Scan(&value.ScopeID, &value.WorkspaceID, &value.RepoPrefix, &value.ProjectID, &value.IdentityVersion)
	if err == sql.ErrNoRows {
		return scope.CodeScope{}, fmt.Errorf("scope %q is not registered", scopeID)
	}
	if err != nil {
		return scope.CodeScope{}, backendErr("scope_lookup", err)
	}
	return value, nil
}

func (s *Store) ListScopesContext(ctx context.Context, filter scope.ScopeFilter) ([]scope.CodeScope, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	query := `SELECT scope_id, workspace_id, repo_prefix, project_id, identity_version FROM code_scopes WHERE 1=1`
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
		if err := rows.Scan(&value.ScopeID, &value.WorkspaceID, &value.RepoPrefix, &value.ProjectID, &value.IdentityVersion); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ScopeID < result[j].ScopeID })
	return result, contextErr(ctx)
}
