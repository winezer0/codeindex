package resolver

import "github.com/winezer0/parser/basetypes"

// shouldPreserveResolvedExternalCall 判断已结构化的标准库 receiver 调用是否应保留。
func shouldPreserveResolvedExternalCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if edge.Source != basetypes.SourceStd || !target.IsResolved {
		return false
	}
	return target.PkgName != "" && target.TypeName != ""
}
