package graph_sqlite

import (
	"context"
	"database/sql"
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
	if readTxFromContext(ctx) == nil {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_begin", err)
		}
		bound := context.WithValue(ctx, readTxContextKey{}, tx)
		page, pageErr := s.ListImportBindingsPageInScopeContext(bound, codeScope, query)
		if pageErr != nil {
			_ = tx.Rollback()
			return graph_store.ImportBindingPage{}, pageErr
		}
		if err := tx.Commit(); err != nil {
			return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_commit", err)
		}
		return page, nil
	}
	return s.listImportBindingsPageInSnapshot(ctx, codeScope, query)
}

// listImportBindingsPageInSnapshot executes both page queries against the bound read transaction.
func (s *Store) listImportBindingsPageInSnapshot(ctx context.Context, codeScope scope.CodeScope, query graph_store.ImportBindingPageQuery) (graph_store.ImportBindingPage, error) {
	if _, err := s.requireRegisteredScopeContext(ctx, codeScope.ScopeID); err != nil {
		return graph_store.ImportBindingPage{}, err
	}
	where := ` WHERE b.scope_id=? AND b.project_id=?`
	args := []any{codeScope.ScopeID, codeScope.ProjectID}
	if value := strings.TrimSpace(query.Language); value != "" {
		where += ` AND b.language=?`
		args = append(args, value)
	}
	if value := strings.TrimSpace(query.ImportPath); value != "" {
		where += ` AND b.import_path LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeImportBindingLike(value)+"%")
	}
	from := `import_bindings b`
	if value := strings.TrimSpace(query.UnitID); value != "" {
		from = `import_bindings b JOIN (` +
			`SELECT scope_id,project_id,file_path,start_line,start_col,binding_ordinal FROM import_bindings ` +
			`WHERE scope_id=? AND project_id=? AND target_unit_id<>'' AND target_unit_id=? UNION ` +
			`SELECT scope_id,project_id,file_path,start_line,start_col,binding_ordinal FROM import_binding_unit_candidates ` +
			`WHERE scope_id=? AND project_id=? AND unit_id=?` +
			`) matched USING(scope_id,project_id,file_path,start_line,start_col,binding_ordinal)`
		args = append([]any{codeScope.ScopeID, codeScope.ProjectID, value, codeScope.ScopeID, codeScope.ProjectID, value}, args...)
	}
	var totalFiles, totalBindings int
	if err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT COUNT(DISTINCT b.file_path), COUNT(*) FROM `+from+where, args...).Scan(&totalFiles, &totalBindings); err != nil {
		return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_count", err)
	}
	pageArgs := append(append([]any(nil), args...), query.Limit, query.Offset)
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `WITH filtered AS (`+
		`SELECT b.* FROM `+from+where+`), selected_files AS (`+
		`SELECT file_path FROM filtered GROUP BY file_path ORDER BY file_path LIMIT ? OFFSET ?)`+
		` SELECT b.* FROM filtered b JOIN selected_files f ON f.file_path=b.file_path`+
		` ORDER BY b.file_path,b.start_line,b.start_col,b.binding_ordinal`, pageArgs...)
	if err != nil {
		return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_query", err)
	}
	defer rows.Close()
	items := make([]graph_store.ImportBinding, 0)
	for rows.Next() {
		var binding graph_store.ImportBinding
		if err := scanImportBinding(rows, &binding); err != nil {
			return graph_store.ImportBindingPage{}, backendErr("import_bindings_page_scan", err)
		}
		items = append(items, binding)
	}
	return graph_store.ImportBindingPage{Items: items, TotalFiles: totalFiles, TotalBindings: totalBindings}, backendErr("import_bindings_page_rows", rows.Err())
}

func escapeImportBindingLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}
