package toolscontract

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// MaxImportFilePageLimit bounds complete-file pages consistently across backends.
const MaxImportFilePageLimit = 500

// ImportCodeUnitHint contains every parser-provided code-unit hint field.
type ImportCodeUnitHint struct {
	UnitKind    string `json:"unit_kind"`
	ModuleID    string `json:"module_id"`
	LogicalPath string `json:"logical_path"`
	DisplayName string `json:"display_name"`
}

// ImportBinding describes one source import for UI traceability.
type ImportBinding struct {
	WorkspaceID         string                    `json:"workspace_id"`
	RepoPrefix          string                    `json:"repo_prefix"`
	ProjectID           string                    `json:"project_id"`
	ScopeID             string                    `json:"scope_id"`
	FilePath            string                    `json:"file_path"`
	Language            string                    `json:"language"`
	ImportSiteID        string                    `json:"import_site_id"`
	RawImportPath       string                    `json:"raw_import_path"`
	ImportPath          string                    `json:"import_path"`
	LocalName           string                    `json:"local_name"`
	ImportedName        string                    `json:"imported_name"`
	ExportedName        string                    `json:"exported_name"`
	DeclaredPackageName string                    `json:"declared_package_name"`
	UnitHint            ImportCodeUnitHint        `json:"unit_hint"`
	TargetUnitID        string                    `json:"target_unit_id"`
	CandidateUnitIDs    []string                  `json:"candidate_unit_ids"`
	BindingKind         string                    `json:"binding_kind"`
	StartLine           int                       `json:"start_line"`
	StartCol            int                       `json:"start_col"` // One-based UTF-8 byte column; zero is unknown.
	BindingOrdinal      int                       `json:"binding_ordinal"`
	ResolutionSource    string                    `json:"resolution_source"`
	Origin              string                    `json:"origin"`
	ModuleClass         basetypes.ModuleClass     `json:"module_class"`
	ResolutionState     basetypes.ResolutionState `json:"resolution_state"`
}

// ImportBindingQuery selects bindings or a complete file page within one project scope.
type ImportBindingQuery struct {
	ExpectedSnapshotIdentity string `json:"expected_snapshot_identity,omitempty"`
	FilePath                 string `json:"file_path,omitempty"`
	WorkspaceID              string `json:"workspace_id,omitempty"`
	RepoPrefix               string `json:"repo_prefix,omitempty"`
	ProjectID                string `json:"project_id,omitempty"`
	ScopeID                  string `json:"scope_id,omitempty"`
	Language                 string `json:"language,omitempty"`
	ImportPath               string `json:"import_path,omitempty"`
	UnitID                   string `json:"unit_id,omitempty"`
	Limit                    int    `json:"limit,omitempty"`
	Offset                   int    `json:"offset,omitempty"`
}

// ImportBindingUnitGroup contains bindings sharing one canonical code-unit identity.
type ImportBindingUnitGroup struct {
	Identity         string                    `json:"identity"`
	HintUnitKind     string                    `json:"hint_unit_kind"`
	HintModuleID     string                    `json:"hint_module_id"`
	HintLogicalPath  string                    `json:"hint_logical_path"`
	HintDisplayName  string                    `json:"hint_display_name"`
	TargetUnitID     string                    `json:"target_unit_id"`
	CandidateUnitIDs []string                  `json:"candidate_unit_ids"`
	ResolutionState  basetypes.ResolutionState `json:"resolution_state"`
	BindingCount     int                       `json:"binding_count"`
	Bindings         []ImportBinding           `json:"bindings"`
}

// ImportBindingFileGroup contains code-unit groups for one source file.
type ImportBindingFileGroup struct {
	Identity     string                   `json:"identity"`
	WorkspaceID  string                   `json:"workspace_id"`
	RepoPrefix   string                   `json:"repo_prefix"`
	ProjectID    string                   `json:"project_id"`
	ScopeID      string                   `json:"scope_id"`
	FilePath     string                   `json:"file_path"`
	BindingCount int                      `json:"binding_count"`
	Units        []ImportBindingUnitGroup `json:"units"`
}

// ImportBindingPage contains one grouped file page and its file and binding totals.
type ImportBindingPage struct {
	SnapshotIdentity string                   `json:"snapshot_identity"`
	Files            []ImportBindingFileGroup `json:"files"`
	TotalFiles       int                      `json:"total_files"`
	TotalBindings    int                      `json:"total_bindings"`
}

// ImportBindingResult preserves persisted bindings and their query snapshot identity.
type ImportBindingResult struct {
	SnapshotIdentity string          `json:"snapshot_identity"`
	Bindings         []ImportBinding `json:"bindings"`
}

// ImportCatalogService exposes persisted import facts and complete file pages.
type ImportCatalogService interface {
	QueryImportBindings(context.Context, ImportBindingQuery) (ImportBindingResult, error)
	QueryImportBindingPage(context.Context, ImportBindingQuery) (ImportBindingPage, error)
}
