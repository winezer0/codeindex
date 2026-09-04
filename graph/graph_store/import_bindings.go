package graph_store

import (
	"context"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ImportBinding stores one source-file import binding.
// The source position identifies the import spec so semantic enrichment can replace
// parser-derived names without leaving stale rows behind.
type ImportBinding struct {
	WorkspaceID         string
	ScopeID             string
	RepoPrefix          string
	ProjectID           string
	FilePath            string
	Language            string
	ImportPath          string
	LocalName           string
	ImportedName        string
	DeclaredPackageName string
	StartLine           int
	StartCol            int
	BindingOrdinal      int
	BindingKind         string
	ResolutionSource    string
	Origin              string
	ModuleClass         basetypes.ModuleClass
	ResolutionState     basetypes.ResolutionState
}

// ValidateImportBinding checks the identity fields required by every backend.
func ValidateImportBinding(binding ImportBinding) error {
	fields := []struct {
		name  string
		value string
	}{
		{"scope ID", binding.ScopeID},
		{"project ID", binding.ProjectID},
		{"file path", binding.FilePath},
		{"import path", binding.ImportPath},
		{"local name", binding.LocalName},
	}
	for _, field := range fields {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("import binding: %s is required", field.name)
		}
	}
	if !basetypes.IsImportBindingKind(binding.BindingKind) {
		return fmt.Errorf("import binding: unsupported binding kind %q", binding.BindingKind)
	}
	return nil
}

// ScopedImportBindingWriter persists bindings using the complete code scope.
type ScopedImportBindingWriter interface {
	ReplaceImportBindingsInScopeContext(context.Context, scope.CodeScope, string, []ImportBinding) error
	UpsertImportBindingsInScopeContext(context.Context, []ImportBinding) error
}

// ScopedImportBindingCleaner removes bindings using the complete code scope.
type ScopedImportBindingCleaner interface {
	DeleteImportBindingsInScopeContext(context.Context, scope.CodeScope, string) error
}

// ScopedImportBindingReader queries bindings using the complete code scope.
type ScopedImportBindingReader interface {
	FindImportBindingInScopeContext(context.Context, scope.CodeScope, string, string) (ImportBinding, bool, error)
	ListImportBindingsInScopeContext(context.Context, scope.CodeScope, string) ([]ImportBinding, error)
}

// ScopedImportBindingSnapshotReader reads every binding in one project scope
// for reverse-dependency and incremental invalidation analysis.
type ScopedImportBindingSnapshotReader interface {
	ListAllImportBindingsInScopeContext(context.Context, scope.CodeScope) ([]ImportBinding, error)
}
