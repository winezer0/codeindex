// Package repoutils 提供仓库前缀相关的工具函数
// 包括未解析目标标识判断、仓库前缀提取等通用工具
package repoutils

import (
	"fmt"
	"os"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// IsUnresolvedTarget 判断节点ID是否为未解析占位标识
// 兼容统一格式 `UNRS::[kind]::...` 和裸格式 `UNRS::<name>`
// 以及多仓库复合格式 `<repoPrefix>::UNRS::...`
func IsUnresolvedTarget(id string) bool {
	return strings.HasPrefix(id, basetypes.UnresolvedNodePrefix) ||
		strings.Contains(id, "::"+string(basetypes.UnresolvedNodePrefix))
}

// UnresolvedName 从未解析目标ID中提取原始符号名称。
// 统一格式 ID 通过 ParseUnifiedNodeID 解析后转换为下游路由字符串；
// 裸 UNRS::<name> 直接返回 <name>。
func UnresolvedName(id string) string {
	if idx := strings.Index(id, "::"+string(basetypes.UnresolvedNodePrefix)); idx >= 0 {
		return effectiveUnresolvedName(id[idx+len("::"+string(basetypes.UnresolvedNodePrefix)):])
	}
	if strings.HasPrefix(id, string(basetypes.UnresolvedNodePrefix)) {
		result := effectiveUnresolvedName(id)
		if strings.Contains(id, "RepoPrefix:") {
			fmt.Fprintf(os.Stderr, "DEBUG UnresolvedName: id=...%s... result=%q\n", id[len(id)-60:], result)
		}
		return result
	}
	return ""
}

// effectiveUnresolvedName 将统一格式的未解析目标ID转换为下游路由字符串，
// 或从裸 UNRS::<name> 中提取名称（兼容存量数据）。
func effectiveUnresolvedName(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.NodeKind == "" && tn.Name == "" {
		// 非统一格式（如存量数据中的 UNRS::key1），直接去除前缀
		return strings.TrimPrefix(id, "UNRS::")
	}

	// 字段访问：直接返回字段名
	if tn.NodeKind == "field" {
		return tn.Name
	}

	// 方法调用
	if tn.NodeKind == "method" {
		name := tn.Method
		if name == "" {
			name = tn.Name
		}
		if tn.TypeName != "" && tn.TypeName != "*" {
			return basetypes.ToNode{NodeKind: tn.NodeKind, TypeName: tn.TypeName, Method: name, PkgName: tn.PkgName, Source: basetypes.SourceImport, Language: tn.Language}.EncodeToNode()
		}
		if tn.PkgName != "" {
			// 包路径限定的外部调用（提取器将 importPath 存入 PkgName）
			return basetypes.ToNode{NodeKind: tn.NodeKind, Method: name, PkgName: tn.PkgName, Source: basetypes.SourceImport, Language: tn.Language}.EncodeToNode()
		}
		return "*." + name
	}

	// 函数调用，带外部包标识
	if tn.NodeKind == "function" && tn.PkgName != "" {
		if tn.Name != "" {
			return basetypes.ToNode{NodeKind: tn.NodeKind, Name: tn.Name, PkgName: tn.PkgName, Source: basetypes.SourceImport, Language: tn.Language}.EncodeToNode()
		}
		return basetypes.ToNode{NodeKind: tn.NodeKind, PkgName: tn.PkgName, Source: basetypes.SourceImport, Language: tn.Language}.EncodeToNode()
	}

	// 导入引用
	if tn.NodeKind == "import" && tn.PkgName != "" {
		return "import::" + tn.PkgName
	}

	// 默认：使用符号名
	if tn.Name != "" {
		return tn.Name
	}
	return ""
}

// UnresolvedRepoPrefix 从未解析目标ID中提取仓库前缀
// 裸格式返回空字符串，多仓库复合格式返回前缀部分
func UnresolvedRepoPrefix(id string) string {
	if idx := strings.Index(id, "::"+string(basetypes.UnresolvedNodePrefix)); idx >= 0 {
		return id[:idx]
	}
	return ""
}
