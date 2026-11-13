package graphview

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// Node owns HTTP node presentation, including virtual endpoints and display metadata.
type Node struct {
	ID                string                      `json:"id"`
	Name              string                      `json:"name"`
	QualName          string                      `json:"qual_name,omitempty"`
	Package           string                      `json:"package,omitempty"` // Canonical package path; rule package filters use this field.
	Kind              string                      `json:"kind"`              // function / method / variable / type / file / ...
	FilePath          string                      `json:"file_path"`
	StartLine         int                         `json:"start_line"`
	StartCol          int                         `json:"start_col,omitempty"`
	EndLine           int                         `json:"end_line,omitempty"`
	EndCol            int                         `json:"end_col,omitempty"`
	Language          string                      `json:"language"` // go / python / java / ...
	ModuleClass       basetypes.ModuleClass       `json:"module_class,omitempty"`
	ResolutionState   basetypes.ResolutionState   `json:"resolution_state,omitempty"`
	DeclarationOrigin basetypes.DeclarationOrigin `json:"declaration_origin,omitempty"`
	CallBoundaryKind  basetypes.CallBoundaryKind  `json:"call_boundary_kind,omitempty"`
	SourceCode        string                      `json:"source_code,omitempty"`
	RepoPrefix        string                      `json:"repo_prefix,omitempty"`
	UnitID            string                      `json:"unit_id,omitempty"`
	UnitKind          string                      `json:"unit_kind,omitempty"`
	WorkspaceID       string                      `json:"workspace_id,omitempty"`
	ProjectID         string                      `json:"project_id,omitempty"`
	ScopeID           string                      `json:"scope_id,omitempty"`
	MatchedField      string                      `json:"matched_field,omitempty"`
	MatchKind         string                      `json:"match_kind,omitempty"`
	// ViewOnly marks a query projection that is not a persisted graph node.
	ViewOnly bool                  `json:"view_only,omitempty"`
	TypeName string                `json:"type_name,omitempty"`
	Ecosys   string                `json:"ecosys,omitempty"`
	ArgCount *basetypes.ArityRange `json:"arg_count,omitempty"`

	// The following fields are optional metadata, may be populated by specific backends
	Signature        string                      `json:"signature,omitempty"`
	Visibility       string                      `json:"visibility,omitempty"`
	Doc              string                      `json:"doc,omitempty"`
	External         bool                        `json:"external,omitempty"`
	NodeMeta         map[string]any              `json:"node_meta,omitempty"`
	AccessScopeState basetypes.AccessScopeState  `json:"access_scope_state,omitempty"`
	AccessScopes     []basetypes.AccessScopeFact `json:"access_scopes,omitempty"`

	// Contract fields expose the persisted contract identity and role without
	// leaking the backend's complete node metadata map.
	ContractID            string         `json:"contract_id,omitempty"`
	ContractType          string         `json:"contract_type,omitempty"`
	ContractRole          string         `json:"contract_role,omitempty"`
	ContractSymbolID      string         `json:"contract_symbol_id,omitempty"`
	ContractOrigin        string         `json:"contract_origin,omitempty"`
	ContractBindingStatus string         `json:"contract_binding_status,omitempty"`
	ContractBindingReason string         `json:"contract_binding_reason,omitempty"`
	ContractMeta          map[string]any `json:"contract_meta,omitempty"`
}

// PresentNode maps native evidence into HTTP display fields.
func PresentNode(node toolscontract.NodeInfo) *Node {
	node = toolscontract.CloneNodeInfo(node)
	result := &Node{
		ID: node.ID, Kind: string(node.Kind), Name: node.Name, QualName: node.QualName, Package: node.Package,
		FilePath: basetypes.NormalizePhysicalPath(node.FilePath), StartLine: node.StartLine, EndLine: node.EndLine, StartCol: node.StartCol, EndCol: node.EndCol,
		Language: node.Language, ModuleClass: node.ModuleClass, ResolutionState: node.ResolutionState,
		DeclarationOrigin: node.DeclarationOrigin, CallBoundaryKind: node.CallBoundaryKind,
		RepoPrefix: node.RepoPrefix, WorkspaceID: node.WorkspaceID, ProjectID: node.ProjectID, ScopeID: node.ScopeID,
		UnitID: node.UnitID, UnitKind: node.UnitKind, TypeName: node.TypeName, Ecosys: node.Ecosys,
		ArgCount: node.ArgCount, NodeMeta: node.Meta,
		AccessScopeState: node.AccessScopeState, AccessScopes: node.AccessScopes,
		External: basetypes.IsExternalNode(&basetypes.Node{ModuleClass: node.ModuleClass, ResolutionState: node.ResolutionState, CallBoundaryKind: node.CallBoundaryKind}),
	}
	if node.ArgCount != nil {
		arity := *node.ArgCount
		if node.ArgCount.Max != nil {
			maximum := *node.ArgCount.Max
			arity.Max = &maximum
		}
		result.ArgCount = &arity
	}
	result.AccessScopes = append([]basetypes.AccessScopeFact(nil), node.AccessScopes...)
	for index := range result.AccessScopes {
		result.AccessScopes[index].Grants = append([]basetypes.AccessGrant(nil), node.AccessScopes[index].Grants...)
	}
	text := func(key string) string { value, _ := result.NodeMeta[key].(string); return value }
	result.Signature, result.Visibility = text(basetypes.MetaSignature), text(basetypes.MetaVisibility)
	result.Doc = text(basetypes.MetaDoc)
	if result.Doc == "" {
		result.Doc = text(basetypes.MetaDocstring)
	}
	if node.Kind == basetypes.KindContract {
		result.ContractID, result.ContractType = text(basetypes.MetaContractID), text(basetypes.MetaContractType)
		result.ContractRole, result.ContractSymbolID = text(basetypes.MetaRole), text(basetypes.MetaSymbolID)
		result.ContractOrigin = text(basetypes.MetaContractOrigin)
		result.ContractBindingStatus, result.ContractBindingReason = text(basetypes.MetaContractBindingStatus), text(basetypes.MetaContractBindingReason)
		result.ContractMeta, _ = result.NodeMeta[basetypes.MetaContractMeta].(map[string]any)
	}
	return result
}
