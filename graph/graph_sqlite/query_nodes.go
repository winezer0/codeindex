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
	return s.queryStructuredNodesContext(ctx, query, true)
}

// QueryNodesWithoutValueFlowDiagnosticsContext pushes the same filters and
// pagination into SQLite while omitting the unused Value Flow diagnostic join.
func (s *Store) QueryNodesWithoutValueFlowDiagnosticsContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	return s.queryStructuredNodesContext(ctx, query, false)
}

func (s *Store) queryStructuredNodesContext(ctx context.Context, query graph_store.NodeQuery, includeValueFlowDiagnostics bool) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	where, args := buildNodeFilter(query)
	columns := lookupNodeCols
	if query.IdentityOnly {
		columns = catalogIdentityCols
	} else if !includeValueFlowDiagnostics {
		columns = storedNodeCols
	}
	querySQL := `SELECT ` + columns + ` FROM nodes WHERE ` + where
	if text := strings.ToLower(strings.TrimSpace(query.Text)); text != "" {
		querySQL += ` ORDER BY CASE
			WHEN LOWER(name) = ? THEN 0
			WHEN LOWER(qual_name) = ? THEN 1
			WHEN LOWER(name) LIKE ? ESCAPE '\' THEN 2
			WHEN LOWER(qual_name) LIKE ? ESCAPE '\' THEN 3
			WHEN LOWER(file_path) LIKE ? ESCAPE '\' THEN 4
			ELSE 5 END, workspace_id, repo_prefix, project_id, language, id`
		escaped := escapeLikePattern(text)
		args = append(args, text, text, escaped+"%", escaped+"%", "%"+escaped+"%")
	} else {
		querySQL += ` ORDER BY workspace_id, repo_prefix, project_id, language, id`
	}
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
	if query.IdentityOnly {
		return queryCatalogIdentities(ctx, s.readQueryer(ctx), querySQL, args...)
	}
	if !includeValueFlowDiagnostics {
		return queryNodesRowsWithDecoder(ctx, s.readQueryer(ctx), querySQL, scanNodeWithoutValueFlowDiagnostics, args...)
	}
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), querySQL, args...)
}
func buildNodeFilter(query graph_store.NodeQuery) (string, []any) {
	parts := []string{"1=1"}
	args := make([]any, 0)
	appendExactStringInFilter(&parts, &args, "name", query.Names)
	appendExactStringInFilter(&parts, &args, "qual_name", query.QualNames)
	if query.Text != "" {
		pattern := "%" + escapeLikePattern(query.Text) + "%"
		parts = append(parts, `(LOWER(id) LIKE ? ESCAPE '\' OR LOWER(name) LIKE ? ESCAPE '\' OR LOWER(qual_name) LIKE ? ESCAPE '\' OR LOWER(file_path) LIKE ? ESCAPE '\')`)
		value := strings.ToLower(pattern)
		args = append(args, value, value, value, value)
	}
	appendStringInFilter(&parts, &args, "kind", query.Kinds)
	appendStringInFilter(&parts, &args, "language", query.Languages)
	appendStringInFilter(&parts, &args, "repo_prefix", query.RepoPrefixes)
	appendStringInFilter(&parts, &args, "workspace_id", query.WorkspaceIDs)
	appendStringInFilter(&parts, &args, "project_id", query.ProjectIDs)
	appendStringInFilter(&parts, &args, "scope_id", query.ScopeIDs)
	if len(query.UnitIDs) > 0 {
		parts = append(parts, "unit_id <> ''")
	}
	appendExactStringInFilter(&parts, &args, "unit_id", query.UnitIDs)
	if len(query.FilePaths) > 0 {
		paths := make([]string, 0, len(query.FilePaths)*2)
		for _, path := range query.FilePaths {
			paths = append(paths, strings.ReplaceAll(path, `\`, "/"), strings.ReplaceAll(path, "/", `\`))
		}
		appendExactStringInFilter(&parts, &args, "file_path", uniqueStrings(paths))
	}
	if len(query.Packages) > 0 {
		packageParts := make([]string, 0, len(query.Packages))
		for _, pkg := range query.Packages {
			pkg = strings.TrimSpace(pkg)
			if pkg == "" {
				continue
			}
			packageParts = append(packageParts, `(LOWER(pkg_name) LIKE ? ESCAPE '\')`)
			pattern := "%" + escapeLikePattern(pkg) + "%"
			args = append(args, strings.ToLower(pattern))
		}
		if len(packageParts) > 0 {
			parts = append(parts, "("+strings.Join(packageParts, " OR ")+")")
		}
	}
	return strings.Join(parts, " AND "), args
}

// uniqueStrings returns unique non-empty values while preserving order.
func uniqueStrings(values []string) []string {
	seen, result := make(map[string]struct{}), make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			result = append(result, value)
		}
	}
	return result
}

// appendExactStringInFilter adds an index-friendly case-sensitive IN predicate.
func appendExactStringInFilter(parts *[]string, args *[]any, column string, values []string) {
	if len(values) == 0 {
		return
	}
	placeholders := strings.TrimPrefix(strings.Repeat(",?", len(values)), ",")
	*parts = append(*parts, column+" IN ("+placeholders+")")
	for _, value := range values {
		*args = append(*args, value)
	}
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

// QueryEdgesContext pushes persisted-edge filtering and pagination into SQLite.
func (s *Store) QueryEdgesContext(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	where, args := buildEdgeFilter(query)
	querySQL := `SELECT ` + qualifiedEdgeColumns() + ` FROM edges e JOIN nodes f ON f.id=e.from_id LEFT JOIN nodes t ON t.id=e.to_id WHERE ` + where + ` ORDER BY e.from_id, e.to_id, e.kind, e.file_path, e.line, e.source_col, e.alias, COALESCE(e.arg_count, ''), e.relation_identity`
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
	return queryEdgesRowsContext(ctx, s.readQueryer(ctx), querySQL, args...)
}

// buildEdgeFilter builds edge-local and endpoint scope predicates.
func buildEdgeFilter(query graph_store.EdgeQuery) (string, []any) {
	parts, args := []string{"1=1"}, make([]any, 0)
	query.Text = strings.TrimSpace(query.Text)
	if query.Text != "" {
		pattern := "%" + escapeLikePattern(query.Text) + "%"
		parts = append(parts, `(LOWER(e.kind||' '||e.from_id||' '||e.to_id||' '||e.file_path||' '||e.alias) LIKE ? ESCAPE '\')`)
		args = append(args, strings.ToLower(pattern))
	}
	kinds := make([]string, len(query.Kinds))
	for index, kind := range query.Kinds {
		kinds[index] = string(kind)
	}
	appendStringInFilter(&parts, &args, "e.kind", kinds)
	appendExactStringInFilter(&parts, &args, "e.from_id", query.FromIDs)
	appendExactStringInFilter(&parts, &args, "e.to_id", query.ToIDs)
	appendEndpointFilters(&parts, &args, "f", query)
	targetParts, targetArgs := []string{"1=1"}, make([]any, 0)
	appendEndpointFilters(&targetParts, &targetArgs, "t", query)
	parts = append(parts, "(t.id IS NULL OR ("+strings.Join(targetParts, " AND ")+"))")
	args = append(args, targetArgs...)
	return strings.Join(parts, " AND "), args
}

// appendEndpointFilters adds scope and package constraints for one endpoint alias.
func appendEndpointFilters(parts *[]string, args *[]any, alias string, query graph_store.EdgeQuery) {
	appendStringInFilter(parts, args, alias+".repo_prefix", query.RepoPrefixes)
	appendStringInFilter(parts, args, alias+".workspace_id", query.WorkspaceIDs)
	appendStringInFilter(parts, args, alias+".project_id", query.ProjectIDs)
	appendStringInFilter(parts, args, alias+".scope_id", query.ScopeIDs)
	if len(query.Packages) == 0 {
		return
	}
	packageParts := make([]string, 0, len(query.Packages))
	for _, pkg := range query.Packages {
		pkg = strings.TrimSpace(pkg)
		if pkg == "" {
			continue
		}
		packageParts = append(packageParts, `(LOWER(`+alias+`.pkg_name) LIKE ? ESCAPE '\')`)
		pattern := "%" + escapeLikePattern(pkg) + "%"
		*args = append(*args, strings.ToLower(pattern))
	}
	if len(packageParts) > 0 {
		*parts = append(*parts, "("+strings.Join(packageParts, " OR ")+")")
	}
}

// qualifiedEdgeColumns qualifies lookup columns for joined queries.
func qualifiedEdgeColumns() string { return "e." + strings.ReplaceAll(lookupEdgeCols, ", ", ", e.") }
