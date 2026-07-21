package resolver

import "github.com/winezer0/parser/basetypes"

// shouldPreserveResolvedExternalCall 判断已结构化的外部调用是否应保留。
func shouldPreserveResolvedExternalCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if !basetypes.IsExternalSource(edge.Source) || !target.IsResolved {
		return false
	}
	return target.PkgName != ""
}
