package resolver

import "github.com/winezer0/parser/basetypes"

// shouldPreserveResolvedExternalCall checks whether a structured external call should be preserved.
func shouldPreserveResolvedExternalCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if !basetypes.IsExternalSource(edge.Source) || !target.IsResolved {
		return false
	}
	return target.PkgName != ""
}
