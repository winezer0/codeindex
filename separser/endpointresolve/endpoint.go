// Package endpointresolve 提供文件级端点路径表达式解析功能。
package endpointresolve

import (
	"strings"
	"unicode"
)

// Resolver 定义路径解析器接口。
type Resolver interface {
	// ResolveConst 根据标识符名解析常量值。
	// 返回空字符串表示未找到。
	ResolveConst(name string) (value string, ok bool)
}

// ResolvePath 解析端点路径字符串。
// 支持三种形式:
//   - 字符串字面量: "/api/users" → "/api/users"
//   - 标识符引用: "userPath" → 通过 Resolver 查找常量值
//   - 复合字面量: 返回原始表达式（作为 fallback）
func ResolvePath(raw string, resolver Resolver) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	if quoted, ok := unwrapQuote(trimmed); ok {
		return quoted
	}

	if strings.Contains(trimmed, "/") {
		return trimmed
	}

	if isCompositeLiteral(trimmed) {
		return trimmed
	}

	if isIdentifier(trimmed) {
		if resolver != nil {
			if value, found := resolver.ResolveConst(trimmed); found {
				return value
			}
		}
		return ""
	}

	return trimmed
}

// unwrapQuote 去除字符串两端的匹配引号并返回解包结果。
// 支持双引号和单引号，引号不匹配时返回 false。
func unwrapQuote(s string) (string, bool) {
	if len(s) < 2 {
		return "", false
	}
	first, last := s[0], s[len(s)-1]
	if first != last {
		return "", false
	}
	if first == '"' || first == '\'' {
		return s[1 : len(s)-1], true
	}
	return "", false
}

// isIdentifier 判断字符串是否为合法标识符。
// 标识符由字母、数字、下划线组成，且不以数字开头。
func isIdentifier(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !(unicode.IsLetter(r) || r == '_') {
				return false
			}
		} else {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				return false
			}
		}
	}
	return true
}

// isCompositeLiteral 判断表达式是否为复合字面量。
// 包含结构体构造、取地址、Map 字面量等运算符特征字符。
func isCompositeLiteral(s string) bool {
	for _, r := range s {
		switch r {
		case '&', '{', '}', ':', '[', ']':
			return true
		}
	}
	return false
}

// ExtractPathFromArgs 从函数调用参数中提取第一个字符串字面量作为路径。
// 例如: publish("order.created", data) → "order.created"
func ExtractPathFromArgs(argsStr string) (path string, ok bool) {
	start := strings.IndexAny(argsStr, `"'`)
	if start < 0 {
		return "", false
	}
	quote := argsStr[start]
	end := strings.IndexByte(argsStr[start+1:], quote)
	if end < 0 {
		return "", false
	}
	return argsStr[start+1 : start+1+end], true
}
