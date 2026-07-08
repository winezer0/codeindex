package basetypes

import "strings"

// UnresolvedMarker 未解析标识前缀
// 提取器在遇到调用/引用目标时，若解析器尚未将其绑定到具体节点，会使用该前缀做标记
//
// 格式说明：
//
//	unresolved::Name                — 旧版/单仓库格式
//	<repoPrefix>::unresolved::Name  — 多仓库拷贝重写格式（用于 copyBulkLocked 逻辑，
//	                                   规避跨仓库主键冲突问题）
//
// 配套方法 IsUnresolvedTarget、UnresolvedName、UnresolvedRepoPrefix
// 可统一解析以上两种格式，上层调用方（解析器、MCP 过滤器、数据流追踪器）
// 无需感知具体编码规则，直接使用即可
const UnresolvedMarker = "unresolved::"

// IsUnresolvedTarget 判断当前ID是否为未解析目标标识
// 兼容纯标识前缀、带仓库前缀两种格式
func IsUnresolvedTarget(id string) bool {
	if id == "" {
		return false
	}
	if strings.HasPrefix(id, UnresolvedMarker) {
		return true
	}
	return strings.Contains(id, "::"+UnresolvedMarker)
}

// UnresolvedName 提取未解析目标里的原始符号名称
// 自动剥离 unresolved:: 前缀以及<repoPrefix>::前缀
// 若不是合法未解析标识，返回空字符串
func UnresolvedName(id string) string {
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, UnresolvedMarker) {
		return id[len(UnresolvedMarker):]
	}
	idx := strings.Index(id, "::"+UnresolvedMarker)
	if idx < 0 {
		return ""
	}
	return id[idx+len("::"+UnresolvedMarker):]
}

// UnresolvedRepoPrefix 从未解析目标ID中提取对应的仓库前缀
// 若为纯单仓库格式、或并非合法未解析占位标识，则返回空字符串
func UnresolvedRepoPrefix(id string) string {
	if id == "" || strings.HasPrefix(id, UnresolvedMarker) {
		return ""
	}
	idx := strings.Index(id, "::"+UnresolvedMarker)
	if idx <= 0 {
		return ""
	}
	return id[:idx]
}
