package graph_store

import "github.com/winezer0/parser/basetypes"

// CatalogNodeIdentity detaches the fields required for endpoint matching and source identity.
// Identity enumeration is not evidence materialization; full reads validate the selected facts.
func CatalogNodeIdentity(node *basetypes.Node) *basetypes.Node {
	if node == nil {
		return nil
	}
	return &basetypes.Node{
		ID: node.ID, Kind: node.Kind, Name: node.Name, QualName: node.QualName,
		FilePath: node.FilePath, StartLine: node.StartLine, StartCol: node.StartCol,
		EndLine: node.EndLine, EndCol: node.EndCol, Language: node.Language,
		ModuleClass: node.ModuleClass, ResolutionState: node.ResolutionState,
		DeclarationOrigin: node.DeclarationOrigin, CallBoundaryKind: node.CallBoundaryKind,
		RepoPrefix: node.RepoPrefix, PkgName: node.PkgName, UnitID: node.UnitID, UnitKind: node.UnitKind,
		WorkspaceID: node.WorkspaceID, ProjectID: node.ProjectID, ScopeID: node.ScopeID,
		TypeName: node.TypeName, Ecosys: node.Ecosys,
	}
}
