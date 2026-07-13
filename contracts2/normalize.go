// Package contracts2 提供 HTTP 路径标准化工具。
package contracts2

import (
	"strconv"
	"strings"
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
// 参数名从路径中的占位符提取，占位符替换为 {p1}/{p2}/...。
//
// 支持三种参数风格：
//   - {name}       → 提取 "name"，替换为 {pN}
//   - :name        → 提取 "name"，替换为 {pN}
//   - <type:name>  → 提取 "name"，替换为 {pN}
//
// 例如:
//
//	"/users/{id}/posts/{pid}" → ("/users/{p1}/posts/{p2}", ["id","pid"])
//	"/users/:id"               → ("/users/{p1}", ["id"])
//	"/users/<int:id>"          → ("/users/{p1}", ["id"])
func NormalizeHTTPPathWithParams(path string) (normalized string, paramNames []string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/", nil
	}
	// 完整 URL 保持原样，不提取参数
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}
	// 确保以 / 开头
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	var builder strings.Builder
	var names []string
	paramIdx := 0
	i := 0

	for i < len(path) {
		switch {
		case path[i] == '{':
			end := strings.IndexByte(path[i+1:], '}')
			if end == -1 {
				builder.WriteByte(path[i])
				i++
				continue
			}
			end += i + 1
			name := path[i+1 : end]
			paramIdx++
			names = append(names, name)
			builder.WriteString("{p")
			builder.WriteString(strconv.Itoa(paramIdx))
			builder.WriteByte('}')
			i = end + 1

		case path[i] == ':':
			start := i + 1
			end := start
			for end < len(path) && path[end] != '/' {
				end++
			}
			name := path[start:end]
			if name != "" {
				paramIdx++
				names = append(names, name)
				builder.WriteString("{p")
				builder.WriteString(strconv.Itoa(paramIdx))
				builder.WriteByte('}')
				i = end
			} else {
				builder.WriteByte(path[i])
				i++
			}

		case path[i] == '<':
			end := strings.IndexByte(path[i+1:], '>')
			if end == -1 {
				builder.WriteByte(path[i])
				i++
				continue
			}
			end += i + 1
			inner := path[i+1 : end]
			// 提取最后一个冒号后的名称
			colonIdx := strings.LastIndexByte(inner, ':')
			name := inner
			if colonIdx != -1 {
				name = inner[colonIdx+1:]
			}
			paramIdx++
			names = append(names, name)
			builder.WriteString("{p")
			builder.WriteString(strconv.Itoa(paramIdx))
			builder.WriteByte('}')
			i = end + 1

		default:
			builder.WriteByte(path[i])
			i++
		}
	}

	result := builder.String()
	// 移除尾部斜杠（根路径除外）
	if len(result) > 1 && strings.HasSuffix(result, "/") {
		result = strings.TrimSuffix(result, "/")
	}

	return result, names
}
