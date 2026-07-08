// Package repoutils 提供仓库前缀相关的工具函数
// 包括未解析目标标识判断、仓库前缀提取等通用工具
package repoutils

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// legacyUnresolvedPrefix 是旧版未解析目标前缀，提取器和存量数据仍可能使用该格式
const legacyUnresolvedPrefix = "unresolved::"

// IsUnresolvedTarget 判断节点ID是否为未解析占位标识
// 兼容三种格式：
//   - 新裸格式 `UNRS::<name>`：解析器直接生成
//   - 旧裸格式 `unresolved::<name>`：存量数据/旧版提取器产生
//   - 多仓库复合格式 `<repoPrefix>::UNRS::<name>`：磁盘后端批量加载时重写的形式
func IsUnresolvedTarget(id string) bool {
	if strings.HasPrefix(id, string(basetypes.UnifiedUnresolvedMarker)) {
		return true
	}
	if strings.HasPrefix(id, legacyUnresolvedPrefix) {
		return true
	}
	return strings.Contains(id, "::"+string(basetypes.UnifiedUnresolvedMarker))
}

// UnresolvedName 从未解析目标ID中提取原始符号名称
// 兼容三种格式：新裸格式、旧裸格式、多仓库复合格式
//
// 对于新的统一格式（UNRS::*），本函数返回的是等价于旧格式的"有效目标"字符串，
// 使下游解析器可按旧格式的前缀规则进行路由派发。例如：
//
//	UNRS::[method]::[]::[]::[-1]::[-1]::[TypeName:*]::[Method:process] → "*.process"
//	UNRS::[function]::[doWork]::[]::[-1]::[-1]::[Language:typescript] → "doWork"
//	UNRS::[import]::[]::[]::[-1]::[-1]::[ImportPath:./helpers]          → "import::./helpers"
func UnresolvedName(id string) string {
	if idx := strings.Index(id, "::"+string(basetypes.UnifiedUnresolvedMarker)); idx >= 0 {
		return effectiveUnresolvedName(id[idx+len("::"+string(basetypes.UnifiedUnresolvedMarker)):])
	}
	if strings.HasPrefix(id, string(basetypes.UnifiedUnresolvedMarker)) {
		return effectiveUnresolvedName(id)
	}
	if strings.HasPrefix(id, legacyUnresolvedPrefix) {
		return strings.TrimPrefix(id, legacyUnresolvedPrefix)
	}
	return ""
}

// effectiveUnresolvedName 将统一格式的未解析目标ID转换为旧格式的等价字符串，
// 使下游解析器可按旧格式的前缀规则（*.methodName、import::path、extern::pkg::sym）进行路由派发。
func effectiveUnresolvedName(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)

	// 方法/字段调用：产生 "*.methodName" 或 "extern::TypeName::method"
	if tn.NodeKind == "method" || tn.NodeKind == "field" {
		name := tn.Method
		if name == "" {
			name = tn.Name
		}
		if tn.TypeName != "" && tn.TypeName != "*" {
			// 具名类型/导入上的外部调用
			return "extern::" + tn.TypeName + "::" + name
		}
		// 内部/未知接收者方法调用
		return "*." + name
	}

	// 函数调用，带外部包标识
	if tn.NodeKind == "function" && tn.Package != "" {
		if tn.Name != "" {
			return "extern::" + tn.Package + "::" + tn.Name
		}
		return "extern::" + tn.Package
	}

	// 导入引用
	if tn.NodeKind == "import" && tn.ImportPath != "" {
		return "import::" + tn.ImportPath
	}

	// 默认：使用符号名
	if tn.Name != "" {
		return tn.Name
	}
	return ""
}

// UnresolvedRepoPrefix 从未解析目标ID中提取仓库前缀
// 裸格式（新旧）均返回空字符串，多仓库复合格式返回前缀部分
func UnresolvedRepoPrefix(id string) string {
	if idx := strings.Index(id, "::"+string(basetypes.UnifiedUnresolvedMarker)); idx >= 0 {
		return id[:idx]
	}
	return ""
}