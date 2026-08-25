package graph_sqlite

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// QueryNodesContext pushes structured node filtering, pagination, and
// cancellation into SQLite.
func (s *Store) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	where, args := buildNodeFilter(query)
	querySQL := `SELECT ` + lookupNodeCols + ` FROM nodes WHERE ` + where +
		` ORDER BY workspace_id, repo_prefix, project_id, language, id`
	if query.Limit > 0 {
		querySQL += " LIMIT ?"
		args = append(args, query.Limit)
	}
	if query.Offset > 0 {
		if query.Limit <= 0 {
			querySQL += " LIMIT -1"
		}
		querySQL += " OFFSET ?"
		args = append(args, query.Offset)
	}
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), querySQL, args...)
}

func buildNodeFilter(query graph_store.NodeQuery) (string, []any) {
	parts := []string{"1=1"}
	args := make([]any, 0)
	if query.Text != "" {
		pattern := "%" + escapeLikePattern(query.Text) + "%"
		parts = append(parts, `(LOWER(name) LIKE ? ESCAPE '\' OR LOWER(qual_name) LIKE ? ESCAPE '\')`)
		args = append(args, strings.ToLower(pattern), strings.ToLower(pattern))
	}
	appendStringInFilter(&parts, &args, "kind", query.Kinds)
	appendStringInFilter(&parts, &args, "language", query.Languages)
	appendStringInFilter(&parts, &args, "repo_prefix", query.RepoPrefixes)
	appendStringInFilter(&parts, &args, "workspace_id", query.WorkspaceIDs)
	appendStringInFilter(&parts, &args, "project_id", query.ProjectIDs)
	appendStringInFilter(&parts, &args, "scope_id", query.ScopeIDs)
	if len(query.Packages) > 0 {
		packageParts := make([]string, 0, len(query.Packages))
		for _, pkg := range query.Packages {
			packageParts = append(packageParts, `(LOWER(pkg_name) LIKE ? ESCAPE '\' OR LOWER(qual_name) LIKE ? ESCAPE '\')`)
			pattern := "%" + escapeLikePattern(pkg) + "%"
			args = append(args, strings.ToLower(pattern), strings.ToLower(pattern))
		}
		parts = append(parts, "("+strings.Join(packageParts, " OR ")+")")
	}
	return strings.Join(parts, " AND "), args
}

func appendStringInFilter(parts *[]string, args *[]any, column string, values []string) {
	if len(values) == 0 {
		return
	}
	placeholders := strings.TrimPrefix(strings.Repeat(",?", len(values)), ",")
	*parts = append(*parts, "LOWER("+column+") IN ("+placeholders+")")
	for _, value := range values {
		*args = append(*args, strings.ToLower(value))
	}
}
