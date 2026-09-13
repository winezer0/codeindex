package importbinding

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes/importrelation"
)

// RelationKind identifies a query-only import relation.
type RelationKind = importrelation.Kind

const (
	// RelationImports represents an ordinary source import site.
	RelationImports = importrelation.KindImport
	// RelationReExports represents a symbol re-export binding.
	RelationReExports = importrelation.KindReExport
)

// Relation is a non-persisted view projected from authoritative import bindings.
type Relation = importrelation.Relation

// ProjectRelations adapts graph-store bindings to the shared query projection.
func ProjectRelations(bindings []graph_store.ImportBinding) []Relation {
	inputs := make([]importrelation.Binding, 0, len(bindings))
	for _, binding := range bindings {
		inputs = append(inputs, importrelation.Binding{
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
	return importrelation.Project(inputs)
}
