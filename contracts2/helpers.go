// Package contracts2 提供 API 契约提取与匹配功能。
package contracts2

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

// FilterNodesByFile 按文件路径过滤节点列表。
func FilterNodesByFile(filePath string, nodes []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range nodes {
		if n != nil && n.FilePath == filePath {
			result = append(result, n)
		}
	}
	return result
}

// FindEnclosingSymbol 查找包含指定行的最近符号节点。
func FindEnclosingSymbol(nodes []*basetypes.Node, line int) string {
	var best *basetypes.Node
	for _, n := range nodes {
		if n != nil && n.StartLine <= line && n.EndLine >= line {
			if best == nil || (n.EndLine-n.StartLine) < (best.EndLine-best.StartLine) {
				best = n
			}
		}
	}
	if best == nil {
		return ""
	}
	if best.QualName != "" {
		return best.QualName
	}
	return best.ID
}

// LineAtOffset 根据字节偏移量计算行号（1-based）。
func LineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, l := range lines {
		pos = pos + len(l) + 1
		if pos > offset {
			return i + 1
		}
	}
	return len(lines)
}

// DetectLanguage 根据文件扩展名检测编程语言。
func DetectLanguage(filePath string) string {
	switch filepath.Ext(filePath) {
	case ".go":
		return "go"
	case ".ts":
		return "typescript"
	case ".tsx":
		return "typescript"
	case ".js":
		return "javascript"
	case ".jsx":
		return "javascript"
	case ".py":
		return "python"
	case ".java":
		return "java"
	case ".kt", ".kts":
		return "kotlin"
	case ".rs":
		return "rust"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".cs":
		return "csharp"
	case ".graphql":
		return "graphql"
	case ".thrift":
		return "thrift"
	case ".proto":
		return "protobuf"
	case ".yaml", ".yml":
		return "yaml"
	case ".env":
		return "env"
	case ".mod":
		return "go"
	case ".svelte":
		return "typescript"
	}
	return ""
}

// ContainsString 判断字符串切片是否包含指定元素。
func ContainsString(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
