package graph_sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

var (
	_ graph_store.ScopedImportBindingWriter  = (*Store)(nil)
	_ graph_store.ScopedImportBindingCleaner = (*Store)(nil)
	_ graph_store.ScopedImportBindingReader  = (*Store)(nil)
)

const importCandidatesArrayError = "import candidates must be a JSON array; rebuild required"

const importBindingColumns = `workspace_id, scope_id, repo_prefix, project_id, file_path, language, import_site_id, raw_import_path, import_path, local_name, imported_name, exported_name, declared_package_name, unit_hint_kind, unit_hint_module_id, unit_hint_logical_path, unit_hint_display_name, target_unit_id, candidate_unit_ids, start_line, start_col, binding_ordinal, binding_kind, resolution_source, origin, module_class, resolution_state`

func (s *Store) ReplaceImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string, bindings []graph_store.ImportBinding) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return err
	}
	canonicalPath, err := canonicalImportPath(filePath)
	if err != nil {
		return err
	}
	scopedBindings := make([]graph_store.ImportBinding, len(bindings))
	for i, binding := range bindings {
		scopedBindings[i], err = applyImportBindingScope(binding, codeScope)
		if err != nil {
			return backendErr("import_bindings_scope_replace_scope", err)
		}
		if err = graph_store.ValidateImportBinding(scopedBindings[i]); err != nil {
			return backendErr("import_bindings_scope_replace_validate", err)
		}
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("import_bindings_scope_replace_begin", err)
	}
	if err := s.ensureScopedModeTransitionContext(ctx, tx); err != nil {
		_ = tx.Rollback()
		return backendErr("import_bindings_scope_replace_mode", err)
	}
	if err := registerScopeContextWithExecutor(ctx, tx, codeScope); err != nil {
		_ = tx.Rollback()
		return backendErr("import_bindings_scope_replace_register", err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM import_bindings WHERE scope_id=? AND project_id=? AND file_path=?`, codeScope.ScopeID, codeScope.ProjectID, canonicalPath); err != nil {
		_ = tx.Rollback()
		return backendErr("import_bindings_scope_replace_delete", err)
	}
	if err = insertImportBindingsContext(ctx, tx, scopedBindings, false); err != nil {
		_ = tx.Rollback()
		return backendErr("import_bindings_scope_replace_insert", err)
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return backendErr("import_bindings_scope_replace_commit", err)
	}
	s.scopedMode.Store(true)
	s.projectionRev.Add(1)
	return nil
}
func (s *Store) DeleteImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return err
	}
	if _, err := s.requireRegisteredScopeContext(ctx, codeScope.ScopeID); err != nil {
		return err
	}
	canonicalPath, err := canonicalImportPath(filePath)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	err = s.writeGraph(ctx, func(tx *sql.Tx) (bool, error) {
		_, err := tx.ExecContext(ctx, `DELETE FROM import_bindings WHERE scope_id=? AND project_id=? AND file_path=?`, codeScope.ScopeID, codeScope.ProjectID, canonicalPath)
		return true, err
	})
	if err != nil {
		return backendErr("import_bindings_scope_delete", err)
	}
	s.projectionRev.Add(1)
	return nil
}
func (s *Store) UpsertImportBindingsInScopeContext(ctx context.Context, bindings []graph_store.ImportBinding) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	for _, binding := range bindings {
		binding.CandidateUnitIDs = graph_store.NormalizeImportCandidates(binding.CandidateUnitIDs)
		if err := validateImportBinding(binding); err != nil {
			return err
		}
		codeScope, err := s.requireRegisteredScopeContext(ctx, binding.ScopeID)
		if err != nil {
			return err
		}
		binding, err = applyImportBindingScope(binding, codeScope)
		if err != nil {
			return err
		}
	}
	canonicalBindings := make([]graph_store.ImportBinding, len(bindings))
	for i, binding := range bindings {
		codeScope, err := s.requireRegisteredScopeContext(ctx, binding.ScopeID)
		if err != nil {
			return err
		}
		canonicalBindings[i], err = applyImportBindingScope(binding, codeScope)
		if err != nil {
			return err
		}
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if len(canonicalBindings) == 0 {
		return nil
	}
	if err := s.writeGraph(ctx, func(tx *sql.Tx) (bool, error) {
		return true, insertImportBindingsContext(ctx, tx, canonicalBindings, true)
	}); err != nil {
		return backendErr("import_bindings_scope_upsert", err)
	}
	s.projectionRev.Add(1)
	return nil
}
func insertImportBindings(exec sqlExecutor, bindings []graph_store.ImportBinding, preserveUserConfig bool) error {
	query := `INSERT INTO import_bindings (` + importBindingColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if preserveUserConfig {
		query += ` ON CONFLICT DO UPDATE SET language=excluded.language, import_site_id=excluded.import_site_id, raw_import_path=excluded.raw_import_path, import_path=excluded.import_path, local_name=excluded.local_name, imported_name=excluded.imported_name, exported_name=excluded.exported_name, declared_package_name=excluded.declared_package_name, unit_hint_kind=excluded.unit_hint_kind, unit_hint_module_id=excluded.unit_hint_module_id, unit_hint_logical_path=excluded.unit_hint_logical_path, unit_hint_display_name=excluded.unit_hint_display_name, target_unit_id=excluded.target_unit_id, candidate_unit_ids=excluded.candidate_unit_ids, binding_kind=excluded.binding_kind, resolution_source=excluded.resolution_source, origin=excluded.origin, module_class=excluded.module_class, resolution_state=excluded.resolution_state WHERE import_bindings.resolution_source <> '` + basetypes.ImportBindingSourceUserConfig + `'`
	}
	for _, b := range bindings {
		var err error
		b.FilePath, err = canonicalImportPath(b.FilePath)
		if err != nil {
			return err
		}
		if err := graph_store.ValidateImportBinding(b); err != nil {
			return err
		}
		if _, err := exec.Exec(query, importBindingArgs(b)...); err != nil {
			return err
		}
	}
	return nil
}
func insertImportBindingsContext(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, bindings []graph_store.ImportBinding, preserveUserConfig bool) error {
	query := `INSERT INTO import_bindings (` + importBindingColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if preserveUserConfig {
		query += ` ON CONFLICT DO UPDATE SET language=excluded.language, import_site_id=excluded.import_site_id, raw_import_path=excluded.raw_import_path, import_path=excluded.import_path, local_name=excluded.local_name, imported_name=excluded.imported_name, exported_name=excluded.exported_name, declared_package_name=excluded.declared_package_name, unit_hint_kind=excluded.unit_hint_kind, unit_hint_module_id=excluded.unit_hint_module_id, unit_hint_logical_path=excluded.unit_hint_logical_path, unit_hint_display_name=excluded.unit_hint_display_name, target_unit_id=excluded.target_unit_id, candidate_unit_ids=excluded.candidate_unit_ids, binding_kind=excluded.binding_kind, resolution_source=excluded.resolution_source, origin=excluded.origin, module_class=excluded.module_class, resolution_state=excluded.resolution_state WHERE import_bindings.resolution_source <> '` + basetypes.ImportBindingSourceUserConfig + `'`
	}
	for _, b := range bindings {
		if err := contextErr(ctx); err != nil {
			return err
		}
		var err error
		b.FilePath, err = canonicalImportPath(b.FilePath)
		if err != nil {
			return err
		}
		if err := graph_store.ValidateImportBinding(b); err != nil {
			return err
		}
		if _, err := exec.ExecContext(ctx, query, importBindingArgs(b)...); err != nil {
			return err
		}
	}
	return nil
}
func registerImportBindingScopesTxContext(ctx context.Context, tx *sql.Tx, bindings []graph_store.ImportBinding) error {
	seen := make(map[string]struct{}, len(bindings))
	for _, binding := range bindings {
		binding.CandidateUnitIDs = graph_store.NormalizeImportCandidates(binding.CandidateUnitIDs)
		if err := validateImportBinding(binding); err != nil {
			return err
		}
		if _, ok := seen[binding.ScopeID]; ok {
			continue
		}
		seen[binding.ScopeID] = struct{}{}
		codeScope := scope.CodeScope{
			WorkspaceID: binding.WorkspaceID, RepoPrefix: binding.RepoPrefix,
			ProjectID: binding.ProjectID, ScopeID: binding.ScopeID,
		}
		if err := scope.ValidateCodeScope(codeScope); err != nil {
			return err
		}
		if err := registerScopeContextWithExecutor(ctx, tx, codeScope); err != nil {
			return err
		}
	}
	return nil
}

const importBindingOrder = ` ORDER BY CASE resolution_source WHEN 'user_config' THEN 0 WHEN 'go_packages' THEN 1 ELSE 2 END, start_line, start_col, binding_ordinal, local_name, import_path, imported_name`

func (s *Store) FindImportBindingInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	if _, err := s.requireRegisteredScopeContext(ctx, codeScope.ScopeID); err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	canonicalPath, err := canonicalImportPath(filePath)
	if err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	row := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT `+importBindingColumns+` FROM import_bindings WHERE scope_id=? AND project_id=? AND file_path=? AND local_name=?`+importBindingOrder+` LIMIT 1`, codeScope.ScopeID, codeScope.ProjectID, canonicalPath, localName)
	var b graph_store.ImportBinding
	err = scanImportBinding(row, &b)
	if err == sql.ErrNoRows {
		return graph_store.ImportBinding{}, false, nil
	}
	return b, err == nil, backendErr("import_bindings_scope_find", err)
}
func (s *Store) ListImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string) ([]graph_store.ImportBinding, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, err
	}
	if _, err := s.requireRegisteredScopeContext(ctx, codeScope.ScopeID); err != nil {
		return nil, err
	}
	canonicalPath, err := canonicalImportPath(filePath)
	if err != nil {
		return nil, err
	}
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT `+importBindingColumns+` FROM import_bindings WHERE scope_id=? AND project_id=? AND file_path=?`+importBindingOrder, codeScope.ScopeID, codeScope.ProjectID, canonicalPath)
	if err != nil {
		return nil, backendErr("import_bindings_scope_list", err)
	}
	defer rows.Close()
	bindings := make([]graph_store.ImportBinding, 0)
	for rows.Next() {
		var binding graph_store.ImportBinding
		if err := scanImportBinding(rows, &binding); err != nil {
			return nil, backendErr("import_bindings_scope_list_scan", err)
		}
		bindings = append(bindings, binding)
	}
	return bindings, backendErr("import_bindings_scope_list_rows", rows.Err())
}

func importBindingArgs(b graph_store.ImportBinding) []any {
	candidates, err := json.Marshal(graph_store.NormalizeImportCandidates(b.CandidateUnitIDs))
	if err != nil {
		panic(fmt.Sprintf("encode import binding candidates: %v", err))
	}
	return []any{b.WorkspaceID, b.ScopeID, b.RepoPrefix, b.ProjectID, b.FilePath, b.Language, b.ImportSiteID,
		b.RawImportPath, b.ImportPath, b.LocalName, b.ImportedName, b.ExportedName,
		b.DeclaredPackageName, b.UnitHint.UnitKind, b.UnitHint.ModuleID, b.UnitHint.LogicalPath,
		b.UnitHint.DisplayName, b.TargetUnitID, string(candidates), b.StartLine, b.StartCol, b.BindingOrdinal,
		b.BindingKind, b.ResolutionSource, b.Origin, b.ModuleClass, b.ResolutionState}
}

type importBindingScanner interface {
	Scan(...any) error
}

func scanImportBinding(scanner importBindingScanner, b *graph_store.ImportBinding) error {
	var candidates string
	if err := scanner.Scan(&b.WorkspaceID, &b.ScopeID, &b.RepoPrefix, &b.ProjectID, &b.FilePath,
		&b.Language, &b.ImportSiteID, &b.RawImportPath, &b.ImportPath, &b.LocalName, &b.ImportedName,
		&b.ExportedName, &b.DeclaredPackageName, &b.UnitHint.UnitKind, &b.UnitHint.ModuleID,
		&b.UnitHint.LogicalPath, &b.UnitHint.DisplayName, &b.TargetUnitID, &candidates, &b.StartLine, &b.StartCol,
		&b.BindingOrdinal, &b.BindingKind, &b.ResolutionSource, &b.Origin, &b.ModuleClass,
		&b.ResolutionState); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(candidates), &b.CandidateUnitIDs); err != nil {
		return err
	}
	if b.CandidateUnitIDs == nil {
		return fmt.Errorf(importCandidatesArrayError)
	}
	return nil
}

// canonicalImportPath normalizes logical source paths before SQLite key operations.
func canonicalImportPath(value string) (string, error) {
	return scope.NormalizeRepositoryPath(value)
}

type sqlExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func applyImportBindingScope(binding graph_store.ImportBinding, codeScope scope.CodeScope) (graph_store.ImportBinding, error) {
	binding.CandidateUnitIDs = graph_store.NormalizeImportCandidates(binding.CandidateUnitIDs)
	for _, pair := range []struct{ name, actual, expected string }{
		{"workspace ID", binding.WorkspaceID, codeScope.WorkspaceID},
		{"repo prefix", binding.RepoPrefix, codeScope.RepoPrefix},
		{"scope ID", binding.ScopeID, codeScope.ScopeID},
		{"project ID", binding.ProjectID, codeScope.ProjectID},
	} {
		if pair.actual != "" && pair.actual != pair.expected {
			return graph_store.ImportBinding{}, fmt.Errorf("import binding: %s does not match code scope", pair.name)
		}
	}
	binding.WorkspaceID = codeScope.WorkspaceID
	binding.ScopeID = codeScope.ScopeID
	binding.RepoPrefix = codeScope.RepoPrefix
	binding.ProjectID = codeScope.ProjectID
	return binding, nil
}
func validateImportBinding(binding graph_store.ImportBinding) error {
	return graph_store.ValidateImportBinding(binding)
}
