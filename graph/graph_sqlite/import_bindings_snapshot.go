package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

var _ graph_store.ScopedImportBindingSnapshotReader = (*Store)(nil)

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
		if err := rows.Scan(&binding.WorkspaceID, &binding.ScopeID, &binding.RepoPrefix, &binding.ProjectID, &binding.FilePath, &binding.Language, &binding.ImportPath, &binding.LocalName, &binding.ImportedName, &binding.DeclaredPackageName, &binding.StartLine, &binding.StartCol, &binding.BindingOrdinal, &binding.BindingKind, &binding.ResolutionSource, &binding.Origin, &binding.ModuleClass, &binding.ResolutionState); err != nil {
			return nil, backendErr("import_bindings_snapshot_scan", err)
		}
		bindings = append(bindings, binding)
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("import_bindings_snapshot_rows", err)
	}
	return bindings, contextErr(ctx)
}
