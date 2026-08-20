package graph_store

import (
	"context"

	"github.com/winezer0/codeindex/scope"
)

// ImportBinding stores one source-file import binding.
// The source position identifies the import spec so semantic enrichment can replace
// parser-derived names without leaving stale rows behind.
type ImportBinding struct {
	WorkspaceID         string
	RepositoryID        string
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
	BindingKind         string
	ResolutionSource    string
	Confidence          string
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
