package workspace

import "strings"

// ParsePnpmWorkspaceYAML 解析 pnpm-workspace.yaml 配置文件，读取顶层 packages 列表中的工作区成员规则
// 本方法采用逐行扫描实现，不依赖 YAML 解析库：该文件结构简单扁平，
// 既能减少第三方依赖，也可规避不同 YAML 库对块序列、行内序列的解析差异。
// 若文件中无 packages 配置项，则返回 nil
func ParsePnpmWorkspaceYAML(source []byte) []string {
	if len(source) == 0 {
		return nil
	}
	var (
		patterns   []string
		inPackages bool
	)
	for _, raw := range strings.Split(string(source), "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// 非缩进行代表顶层配置键，匹配到 packages 则进入对应配置区，其他键则退出
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			// The key is the text before the first ':'. Taking the
			// substring (rather than trimming a trailing ':') keeps
			// `packages: [...]` — an inline flow sequence on the same
			// line — recognised as the `packages` key.
			key := trimmed
			if i := strings.IndexByte(trimmed, ':'); i >= 0 {
				key = trimmed[:i]
			}
			key = strings.TrimSpace(key)
			// `packages:` may inline a flow sequence on the same line
			// (`packages: ["a/*", "b/*"]`) — handle that before
			// switching into block-sequence mode.
			if key == "packages" {
				if idx := strings.Index(trimmed, "["); idx >= 0 {
					patterns = append(patterns, parseYAMLFlowSequence(trimmed[idx:])...)
					inPackages = false
					continue
				}
				inPackages = true
				continue
			}
			inPackages = false
			continue
		}
		if !inPackages {
			continue
		}
		// Inside `packages:` — block-sequence entries look like
		// `  - 'packages/*'`.
		if !strings.HasPrefix(trimmed, "-") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		item = unquoteYAMLScalar(item)
		if item != "" {
			patterns = append(patterns, item)
		}
	}
	return cleanPatterns(patterns)
}
