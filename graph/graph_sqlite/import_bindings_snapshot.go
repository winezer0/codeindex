package graph_sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

var _ graph_store.ScopedImportBindingSnapshotReader = (*Store)(nil)
var _ graph_store.ScopedImportBindingPageReader = (*Store)(nil)

// ListAllImportBindingsInScopeContext returns every binding in a project scope
// in stable source-position order.
func (s *Store) ListAllImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope) ([]graph_store.ImportBinding, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, err
	}
	if _, err := s.requireRegisteredScopeContext(ctx, codeScope.ScopeID); err != nil {
		return nil, err
	}
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `
SELECT `+importBindingColumns+` FROM import_bindings
WHERE scope_id = ? AND project_id = ?
ORDER BY file_path, start_line, start_col, binding_ordinal`, codeScope.ScopeID, codeScope.ProjectID)
	if err != nil {
		return nil, backendErr("import_bindings_snapshot_query", err)
	}
	defer rows.Close()
	bindings := make([]graph_store.ImportBinding, 0)
	for rows.Next() {
		var binding graph_store.ImportBinding
		if err := scanImportBinding(rows, &binding); err != nil {
			return nil, backendErr("import_bindings_snapshot_scan", err)
		}
		bindings = append(bindings, binding)
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("import_bindings_snapshot_rows", err)
	}
	return bindings, contextErr(ctx)
}

// ListImportBindingsPageInScopeContext returns one filtered database page.
func (s *Store) ListImportBindingsPageInScopeContext(ctx context.Context, codeScope scope.CodeScope, query graph_store.ImportBindingPageQuery) (graph_store.ImportBindingPage, error) {
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return graph_store.ImportBindingPage{}, err
	}
	if query.Limit <= 0 || query.Limit > 500 || query.Offset < 0 {
		return graph_store.ImportBindingPage{}, fmt.Errorf("import binding page: invalid limit or offset")
	}
	where := ` WHERE scope_id=? AND project_id=?`
	args := []any{codeScope.ScopeID, codeScope.ProjectID}
	if value := strings.TrimSpace(query.Language); value != "" {
		where += ` AND language=?`
		args = append(args, value)
	}
	if value := strings.TrimSpace(query.ImportPath); value != "" {
		where += ` AND import_path LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeImportBindingLike(value)+"%")
	}
	if value := strings.TrimSpace(query.TargetUnitID); value != "" {
		where += ` AND target_unit_id=?`
		args = append(args, value)
	}
	var total int
	if err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM import_bindings`+where, args...).Scan(&total); err != nil {
		return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_count", err)
	}
	pageArgs := append(append([]any(nil), args...), query.Limit, query.Offset)
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT `+importBindingColumns+` FROM import_bindings`+where+` ORDER BY file_path,start_line,start_col,binding_ordinal LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_query", err)
	}
	defer rows.Close()
	items := make([]graph_store.ImportBinding, 0, query.Limit)
	for rows.Next() {
		var binding graph_store.ImportBinding
		if err := scanImportBinding(rows, &binding); err != nil {
			return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_scan", err)
		}
		items = append(items, binding)
	}
	return graph_store.ImportBindingPage{Items: items, Total: total}, backendErr("import_bindings_page_rows", rows.Err())
}

func escapeImportBindingLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
