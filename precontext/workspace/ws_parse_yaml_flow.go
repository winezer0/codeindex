package workspace

import "strings"

// parseYAMLFlowSequence 解析单行 YAML 行内数组格式（如 ["a/*", 'b/*']）并提取内部字符串项
// 仅适配 pnpm 工作区配置使用的单层字符串列表结构
func parseYAMLFlowSequence(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if s == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		item := unquoteYAMLScalar(strings.TrimSpace(part))
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}
