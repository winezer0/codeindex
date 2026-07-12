// Package contracts2 提供 HTTP 路径标准化工具。
package contracts2

import "strings"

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
