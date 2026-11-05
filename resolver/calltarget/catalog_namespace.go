package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// catalogNamespaceCallableKind recognizes declared package functions without converting actual receiver calls.
func catalogNamespaceCallableKind(edge *basetypes.Edge, target basetypes.ToNode, language, packagePath, name string) basetypes.NodeKind {
	if target.NodeKind != basetypes.KindMethod || target.TypeName != "" && target.TypeName != "*" || edgeReceiverName(edge) != "" || edge.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 {
		return target.NodeKind
	}
	if _, ok := stdlib.LookupFunction(language, packagePath, name); ok {
		return basetypes.KindFunction
	}
	if _, ok := externalapi.LookupFunction(language, packagePath, name); ok {
		return basetypes.KindFunction
	}
	return target.NodeKind
}
