package graph_sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var (
	_ graph_store.ImportBindingWriter  = (*Store)(nil)
	_ graph_store.ImportBindingReader  = (*Store)(nil)
	_ graph_store.ImportBindingCleaner = (*Store)(nil)
)

// ReplaceImportBindingsContext replaces one file's persisted bindings with cancellation support.
func (s *Store) ReplaceImportBindingsContext(ctx context.Context, repoPrefix, filePath string, bindings []graph_store.ImportBinding) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("import_bindings_replace_begin", err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM import_bindings WHERE repo_prefix = ? AND file_path = ?`, repoPrefix, canonicalImportPath(filePath)); err != nil {
		_ = tx.Rollback()
		return backendErr("import_bindings_replace_delete", err)
	}
	if err = insertImportBindingsContext(ctx, tx, bindings, false); err != nil {
		_ = tx.Rollback()
		return backendErr("import_bindings_replace_insert", err)
	}
	return backendErr("import_bindings_replace_commit", tx.Commit())
}

const importBindingColumns = `repo_prefix, project_id, file_path, language, import_path, local_name, imported_name, declared_package_name, start_line, start_col, binding_kind, resolution_source, confidence`

// DeleteImportBindingsContext removes one file's persisted bindings with cancellation support.
func (s *Store) DeleteImportBindingsContext(ctx context.Context, repoPrefix, filePath string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM import_bindings WHERE repo_prefix = ? AND file_path = ?`, repoPrefix, canonicalImportPath(filePath))
	return backendErr("import_bindings_delete", err)
}

// UpsertImportBindingsContext writes semantic bindings with cancellation support.
func (s *Store) UpsertImportBindingsContext(ctx context.Context, bindings []graph_store.ImportBinding) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return backendErr("import_bindings_upsert", insertImportBindingsContext(ctx, s.db, bindings, true))
}

func insertImportBindings(exec sqlExecutor, bindings []graph_store.ImportBinding, preserveUserConfig bool) error {
	query := `INSERT INTO import_bindings (` + importBindingColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if preserveUserConfig {
		query += ` ON CONFLICT(repo_prefix, project_id, file_path, start_line, start_col) DO UPDATE SET language=excluded.language, import_path=excluded.import_path, local_name=excluded.local_name, imported_name=excluded.imported_name, declared_package_name=excluded.declared_package_name, binding_kind=excluded.binding_kind, resolution_source=excluded.resolution_source, confidence=excluded.confidence WHERE import_bindings.resolution_source <> '` + basetypes.ImportBindingSourceUserConfig + `'`
	}
	for _, b := range bindings {
		b.FilePath = canonicalImportPath(b.FilePath)
		if _, err := exec.Exec(query, b.RepoPrefix, b.ProjectID, b.FilePath, b.Language, b.ImportPath, b.LocalName, b.ImportedName, b.DeclaredPackageName, b.StartLine, b.StartCol, b.BindingKind, b.ResolutionSource, b.Confidence); err != nil {
			return err
		}
	}
	return nil
}

func insertImportBindingsContext(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, bindings []graph_store.ImportBinding, preserveUserConfig bool) error {
	query := `INSERT INTO import_bindings (` + importBindingColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if preserveUserConfig {
		query += ` ON CONFLICT(repo_prefix, project_id, file_path, start_line, start_col) DO UPDATE SET language=excluded.language, import_path=excluded.import_path, local_name=excluded.local_name, imported_name=excluded.imported_name, declared_package_name=excluded.declared_package_name, binding_kind=excluded.binding_kind, resolution_source=excluded.resolution_source, confidence=excluded.confidence WHERE import_bindings.resolution_source <> '` + basetypes.ImportBindingSourceUserConfig + `'`
	}
	for _, b := range bindings {
		if err := contextErr(ctx); err != nil {
			return err
		}
		b.FilePath = canonicalImportPath(b.FilePath)
		if _, err := exec.ExecContext(ctx, query, b.RepoPrefix, b.ProjectID, b.FilePath, b.Language, b.ImportPath, b.LocalName, b.ImportedName, b.DeclaredPackageName, b.StartLine, b.StartCol, b.BindingKind, b.ResolutionSource, b.Confidence); err != nil {
			return err
		}
	}
	return nil
}

const importBindingOrder = ` ORDER BY CASE resolution_source WHEN 'user_config' THEN 0 WHEN 'go_packages' THEN 1 ELSE 2 END, start_line, start_col`

// FindImportBindingContext is the context-aware binding lookup.
func (s *Store) FindImportBindingContext(ctx context.Context, repoPrefix, projectID, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	row := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT `+importBindingColumns+` FROM import_bindings WHERE repo_prefix=? AND project_id=? AND file_path=? AND local_name=?`+importBindingOrder+` LIMIT 1`, repoPrefix, projectID, canonicalImportPath(filePath), localName)
	var b graph_store.ImportBinding
	err := row.Scan(&b.RepoPrefix, &b.ProjectID, &b.FilePath, &b.Language, &b.ImportPath, &b.LocalName, &b.ImportedName, &b.DeclaredPackageName, &b.StartLine, &b.StartCol, &b.BindingKind, &b.ResolutionSource, &b.Confidence)
	if err == sql.ErrNoRows {
		return graph_store.ImportBinding{}, false, nil
	}
	return b, err == nil, backendErr("import_bindings_find", err)
}

// ListImportBindingsContext is the context-aware binding list lookup.
func (s *Store) ListImportBindingsContext(ctx context.Context, repoPrefix, projectID, filePath string) ([]graph_store.ImportBinding, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT `+importBindingColumns+` FROM import_bindings WHERE repo_prefix=? AND project_id=? AND file_path=?`+importBindingOrder, repoPrefix, projectID, canonicalImportPath(filePath))
	if err != nil {
		return nil, backendErr("import_bindings_list", err)
	}
	defer rows.Close()
	bindings := make([]graph_store.ImportBinding, 0)
	for rows.Next() {
		var binding graph_store.ImportBinding
		if err := rows.Scan(&binding.RepoPrefix, &binding.ProjectID, &binding.FilePath, &binding.Language, &binding.ImportPath, &binding.LocalName, &binding.ImportedName, &binding.DeclaredPackageName, &binding.StartLine, &binding.StartCol, &binding.BindingKind, &binding.ResolutionSource, &binding.Confidence); err != nil {
			return nil, backendErr("import_bindings_list_scan", err)
		}
		bindings = append(bindings, binding)
	}
	return bindings, backendErr("import_bindings_list_rows", rows.Err())
}

// canonicalImportPath normalizes logical source paths before SQLite key operations.
func canonicalImportPath(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
}

type sqlExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
}
