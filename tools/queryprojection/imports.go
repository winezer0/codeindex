package queryprojection

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// ImportBindingFromStored returns a detached public import fact.
func ImportBindingFromStored(item graph_store.ImportBinding) toolscontract.ImportBinding {
	hint := toolscontract.ImportCodeUnitHint{UnitKind: item.UnitHint.UnitKind, ModuleID: item.UnitHint.ModuleID, LogicalPath: item.UnitHint.LogicalPath, DisplayName: item.UnitHint.DisplayName}
	return toolscontract.ImportBinding{WorkspaceID: item.WorkspaceID, RepoPrefix: item.RepoPrefix, ProjectID: item.ProjectID, ScopeID: item.ScopeID, FilePath: item.FilePath, Language: item.Language, ImportSiteID: item.ImportSiteID, RawImportPath: item.RawImportPath, ImportPath: item.ImportPath, LocalName: item.LocalName, ImportedName: item.ImportedName, ExportedName: item.ExportedName, DeclaredPackageName: item.DeclaredPackageName, UnitHint: hint, TargetUnitID: item.TargetUnitID, CandidateUnitIDs: detachedImportStrings(item.CandidateUnitIDs), BindingKind: item.BindingKind, StartLine: item.StartLine, StartCol: item.StartCol, BindingOrdinal: item.BindingOrdinal, ResolutionSource: item.ResolutionSource, Origin: item.Origin, ModuleClass: item.ModuleClass, ResolutionState: item.ResolutionState}
}

// detachedImportStrings copies optional storage slices for stable API serialization.
func detachedImportStrings(values []string) []string {
	return append([]string{}, values...)
}

// ImportFiles projects canonical file/unit groups without regrouping their facts.
func ImportFiles(files []importbinding.ImportedFile) []toolscontract.ImportBindingFileGroup {
	result := make([]toolscontract.ImportBindingFileGroup, 0, len(files))
	for _, file := range files {
		units := make([]toolscontract.ImportBindingUnitGroup, 0, len(file.Units))
		fileBindingCount := 0
		for _, unit := range file.Units {
			bindings := make([]toolscontract.ImportBinding, 0, len(unit.Bindings))
			for _, binding := range unit.Bindings {
				bindings = append(bindings, ImportBindingFromStored(binding))
			}
			fileBindingCount += unit.BindingCount
			units = append(units, toolscontract.ImportBindingUnitGroup{Identity: unit.Identity, HintUnitKind: unit.UnitHint.UnitKind, HintModuleID: unit.UnitHint.ModuleID, HintLogicalPath: unit.UnitHint.LogicalPath, HintDisplayName: unit.UnitHint.DisplayName, TargetUnitID: unit.TargetUnitID, CandidateUnitIDs: detachedImportStrings(unit.CandidateUnitIDs), ResolutionState: unit.ResolutionState, BindingCount: unit.BindingCount, Bindings: bindings})
		}
		result = append(result, toolscontract.ImportBindingFileGroup{Identity: file.Identity, WorkspaceID: file.WorkspaceID, RepoPrefix: file.RepoPrefix, ProjectID: file.ProjectID, ScopeID: file.ScopeID, FilePath: file.FilePath, BindingCount: fileBindingCount, Units: units})
	}
	return result
}
