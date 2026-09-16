package importbinding

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ProjectRelations adapts graph-store bindings to the shared query projection.
// ImportBinding remains the persistence/query binding contract; this package
// only derives a relation projection and intentionally does not merge or
// redefine ImportBinding with basetypes.Binding.
func ProjectRelations(bindings []graph_store.ImportBinding) []basetypes.Relation {
	inputs := make([]basetypes.Binding, 0, len(bindings))
	for _, binding := range bindings {
		inputs = append(inputs, basetypes.Binding{
			WorkspaceID: binding.WorkspaceID, RepoPrefix: binding.RepoPrefix,
			ProjectID: binding.ProjectID, ScopeID: binding.ScopeID,
			FilePath: binding.FilePath, Language: binding.Language,
			ImportSiteID: binding.ImportSiteID, ImportPath: binding.ImportPath,
			LocalName: binding.LocalName, ImportedName: binding.ImportedName, ExportedName: binding.ExportedName,
			TargetUnitID: binding.TargetUnitID, CandidateUnitIDs: binding.CandidateUnitIDs,
			BindingKind: binding.BindingKind, StartLine: binding.StartLine, StartCol: binding.StartCol,
			ResolutionState: binding.ResolutionState,
		})
	}
	return basetypes.Project(inputs)
}
