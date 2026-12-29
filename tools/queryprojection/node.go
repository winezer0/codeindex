package queryprojection

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// EvidenceNodeInfoFromNode preserves graph identity and metadata for flow evidence consumers.
func EvidenceNodeInfoFromNode(node *basetypes.Node) toolscontract.NodeInfo {
	result := NodeInfoFromNode(node)
	if node == nil {
		return result
	}
	result.Meta = graphcopy.CloneMeta(node.Meta)
	result.AccessScopeState = node.AccessScopeState
	result.AccessScopes = append([]basetypes.AccessScopeFact(nil), node.AccessScopes...)
	for i := range result.AccessScopes {
		result.AccessScopes[i].Grants = append([]basetypes.AccessGrant(nil), node.AccessScopes[i].Grants...)
	}
	result.ResolutionState, result.DeclarationOrigin = node.ResolutionState, node.DeclarationOrigin
	result.CallBoundaryKind = node.CallBoundaryKind
	result.UnitID, result.UnitKind = node.UnitID, node.UnitKind
	result.TypeName, result.Ecosys = node.TypeName, node.Ecosys
	if node.ArgCount != nil {
		arity := *node.ArgCount
		if node.ArgCount.Max != nil {
			maximum := *node.ArgCount.Max
			arity.Max = &maximum
		}
		result.ArgCount = &arity
	}
	return result
}

// NodeInfoFromNode projects canonical identity and source positions for compact query results.
func NodeInfoFromNode(node *basetypes.Node) toolscontract.NodeInfo {
	if node == nil {
		return toolscontract.NodeInfo{}
	}
	parameterKind, _ := node.Meta[basetypes.MetaParameterKind].(string)
	referenceMode, _ := node.Meta[basetypes.MetaReferenceMode].(string)
	sourceName, _ := node.Meta[basetypes.MetaParameterSourceName].(string)
	variadic, _ := node.Meta[basetypes.MetaVariadic].(bool)
	receiver, _ := node.Meta[basetypes.MetaReceiverBinding].(string)
	result := toolscontract.NodeInfo{
		ID: node.ID, Kind: node.Kind, Name: node.Name, QualName: node.QualName,
		TypeName: node.TypeName, ResolutionState: node.ResolutionState,
		Package: node.PkgName, FilePath: node.FilePath, StartLine: node.StartLine, EndLine: node.EndLine,
		StartCol: node.StartCol, EndCol: node.EndCol, Language: node.Language,
		RepoPrefix: node.RepoPrefix, WorkspaceID: node.WorkspaceID, ProjectID: node.ProjectID, ScopeID: node.ScopeID,
		ModuleClass: node.ModuleClass, ParameterPosition: nodeMetadataInt(node.Meta[basetypes.MetaPosition]),
		ParameterKind: parameterKind, ParameterSourceName: sourceName, Variadic: variadic,
		ReferenceMode: referenceMode, ReceiverBinding: receiver,
	}
	if condition, ok := node.Meta[basetypes.MetaCallableAvailability].(string); ok && condition != "" {
		result.Meta = map[string]any{basetypes.MetaCallableAvailability: condition}
	}
	return result
}

// nodeMetadataInt accepts persisted and in-memory numeric representations.
func nodeMetadataInt(value any) int {
	switch value := value.(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}
