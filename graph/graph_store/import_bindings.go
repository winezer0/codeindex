package graph_store

import "context"

// ImportBinding stores one source-file import binding.
// The source position identifies the import spec so semantic enrichment can replace
// parser-derived names without leaving stale rows behind.
type ImportBinding struct {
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

// ImportBindingWriter persists file-scoped import bindings.
type ImportBindingWriter interface {
	ReplaceImportBindingsContext(context.Context, string, string, []ImportBinding) error
	UpsertImportBindingsContext(context.Context, []ImportBinding) error
}

// ImportBindingCleaner removes bindings owned by one repository file.
type ImportBindingCleaner interface {
	DeleteImportBindingsContext(context.Context, string, string) error
}

// ImportBindingReader queries bindings visible in one source file.
type ImportBindingReader interface {
	FindImportBindingContext(context.Context, string, string, string, string) (ImportBinding, bool, error)
	ListImportBindingsContext(context.Context, string, string, string) ([]ImportBinding, error)
}

// ContextImportBindingReader is the cancellation-aware binding capability for
// context-only graph readers. It deliberately keeps binding capabilities
// separate from the base store contract.
type ContextImportBindingReader = ImportBindingReader
