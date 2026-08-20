package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// ListProjectScopesContext returns grouped project scopes using SQLite aggregation.
func (s *Store) ListProjectScopesContext(ctx context.Context) ([]graph_store.ProjectScope, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT scope_id, workspace_id, repository_id, repo_prefix, project_id, language, COUNT(*) FROM nodes GROUP BY scope_id, workspace_id, repository_id, repo_prefix, project_id, language ORDER BY workspace_id, repo_prefix, repository_id, project_id, language`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]graph_store.ProjectScope, 0)
	for rows.Next() {
		var scope graph_store.ProjectScope
		if err := rows.Scan(&scope.ScopeID, &scope.WorkspaceID, &scope.RepositoryID, &scope.RepoPrefix, &scope.ProjectID, &scope.Language, &scope.NodeCount); err != nil {
			return nil, err
		}
		result = append(result, scope)
	}
	return result, rows.Err()
}
