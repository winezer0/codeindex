package graph_store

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
	ReplaceImportBindings(repoPrefix, filePath string, bindings []ImportBinding) error
	UpsertImportBindings(bindings []ImportBinding) error
}

// ImportBindingCleaner removes bindings owned by one repository file.
type ImportBindingCleaner interface {
	DeleteImportBindings(repoPrefix, filePath string) error
}

// ImportBindingReader queries bindings visible in one source file.
type ImportBindingReader interface {
	FindImportBinding(repoPrefix, projectID, filePath, localName string) (ImportBinding, bool, error)
	ListImportBindings(repoPrefix, projectID, filePath string) ([]ImportBinding, error)
}
