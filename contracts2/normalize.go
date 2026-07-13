// Package contracts2 提供 HTTP 路径标准化工具。
package contracts2

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// NormalizeHTTPPath 标准化 HTTP 路径。
// 对于完整 URL（如 https://api.example.com/users），保持原样。
// 对于路径（如 /users），确保以 / 开头且不以 / 结尾。
func NormalizeHTTPPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	// 保持完整 URL 不变
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	// 移除尾部斜杠（根路径除外）
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

// NormalizeHTTPPathWithParams 标准化 HTTP 路径并返回原始参数名列表。
// 完整 URL 保持原样不提取参数；路径中的占位符替换为 {p1}/{p2}/...。
// 内部委托给 basetypes.NormalizeRoutePath。
func NormalizeHTTPPathWithParams(path string) (normalized string, paramNames []string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/", nil
	}
	// 完整 URL 保持原样，不提取参数
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}
	// 委托给 parser 层统一实现
	return basetypes.NormalizeRoutePath(path)
}
