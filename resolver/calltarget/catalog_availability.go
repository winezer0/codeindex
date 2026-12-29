package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/system"
)

// catalogTargetAvailable shares target-environment admission across every materializer.
func catalogTargetAvailable(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil {
		return false
	}
	return system.CallableAvailable(system.SymbolIdentity{
		Language: target.Language, Layer: target.SystemLayer, Package: target.PkgName,
		Receiver: target.TypeName, Name: target.SymbolName(), Kind: target.NodeKind,
		Environment: basetypes.SystemEnvironmentFromMeta(edge.Meta),
	})
}

// catalogNodeAvailable keeps source declarations independent of synthetic catalog availability.
func catalogNodeAvailable(edge *basetypes.Edge, node *basetypes.Node) bool {
	if node == nil || node.FilePath != "" {
		return true
	}
	return catalogTargetAvailable(edge, basetypes.ToNode{Language: node.Language, SystemLayer: node.SystemLayer, PkgName: node.PkgName, TypeName: node.TypeName, Name: node.Name, NodeKind: node.Kind})
}
