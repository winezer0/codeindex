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
	ImportSiteID        string
	RawImportPath       string
	ImportPath          string
	LocalName           string
	ImportedName        string
	ExportedName        string
	DeclaredPackageName string
	UnitHint            basetypes.CodeUnitHint
	TargetUnitID        string
	CandidateUnitIDs    []string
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
		{"language", binding.Language},
		{"resolution source", binding.ResolutionSource},
		{"import site ID", binding.ImportSiteID},
	}
	for _, field := range fields {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("import binding: %s is required", field.name)
		}
	}
	if binding.BindingKind != basetypes.ImportBindingKindDynamic && strings.TrimSpace(binding.ImportPath) == "" {
		return fmt.Errorf("import binding: import path is required for %s", binding.BindingKind)
	}
	if binding.BindingKind == basetypes.ImportBindingKindDynamic && strings.TrimSpace(binding.ImportPath) == "" && strings.TrimSpace(binding.RawImportPath) == "" {
		return fmt.Errorf("import binding: dynamic import requires raw import path")
	}
	if importBindingRequiresLocalName(binding.BindingKind) && strings.TrimSpace(binding.LocalName) == "" {
		return fmt.Errorf("import binding: local name is required for %s", binding.BindingKind)
	}
	if binding.UnitHint.UnitKind != "" && !basetypes.IsCodeUnitKind(binding.UnitHint.UnitKind) {
		return fmt.Errorf("import binding: unsupported unit hint kind %q", binding.UnitHint.UnitKind)
	}
	if binding.TargetUnitID != "" && binding.ResolutionState != basetypes.ResolutionResolved {
		return fmt.Errorf("import binding: target unit ID requires resolved state")
	}
	seenCandidates := make(map[string]struct{}, len(binding.CandidateUnitIDs))
	for _, candidate := range binding.CandidateUnitIDs {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			return fmt.Errorf("import binding: candidate unit ID is empty")
		}
		if _, exists := seenCandidates[candidate]; exists {
			return fmt.Errorf("import binding: duplicate candidate unit ID %q", candidate)
		}
		seenCandidates[candidate] = struct{}{}
	}
	if binding.ResolutionState == basetypes.ResolutionAmbiguous && len(binding.CandidateUnitIDs) < 2 {
		return fmt.Errorf("import binding: ambiguous state requires at least two candidate units")
	}
	if binding.TargetUnitID != "" && len(binding.CandidateUnitIDs) > 0 {
		if _, exists := seenCandidates[binding.TargetUnitID]; !exists {
			return fmt.Errorf("import binding: resolved target is missing from candidate units")
		}
	}
	if !basetypes.IsImportBindingKind(binding.BindingKind) {
		return fmt.Errorf("import binding: unsupported binding kind %q", binding.BindingKind)
	}
	return nil
}

func importBindingRequiresLocalName(kind string) bool {
	switch kind {
	case basetypes.ImportBindingKindPackage, basetypes.ImportBindingKindDefault,
		basetypes.ImportBindingKindNamed, basetypes.ImportBindingKindNamespace,
		basetypes.ImportBindingKindStaticMember:
		return true
	default:
		return false
	}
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

// ImportBindingPageQuery describes database-side import binding filtering and pagination.
type ImportBindingPageQuery struct {
	Language   string
	ImportPath string
	UnitID     string
	Limit      int
	Offset     int
}

// ImportBindingPage contains complete bindings for one stable file page.
type ImportBindingPage struct {
	Items         []ImportBinding
	TotalFiles    int
	TotalBindings int
}

// ScopedImportBindingPageReader reads a filtered page without loading the full scope.
type ScopedImportBindingPageReader interface {
	ListImportBindingsPageInScopeContext(context.Context, scope.CodeScope, ImportBindingPageQuery) (ImportBindingPage, error)
}

// NormalizeImportCandidates copies nonempty candidate IDs in stable first-seen order.
func NormalizeImportCandidates(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}
