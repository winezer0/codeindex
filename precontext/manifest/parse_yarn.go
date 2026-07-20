package manifest

import (
	"bufio"
	"bytes"
	"sort"
	"strings"
)

// ParseYarnLock 解析 Yarn v1 经典版锁文件，将每一条已锁定依赖解析为 Spec 结构并返回。
// 该文件采用 Yarn 自定义伪 YAML 格式：依赖块以空行分隔，每个块以一个或多个
// 「包名@版本范围」键开头，后续跟随 version "X.Y.Z" 记录实际版本。
// 本解析器基于行扫描实现，设计力求精简：仅提取每个依赖块的最终锁定版本，
// 忽略其余字段（解析地址、完整性校验值、子依赖等，图检索场景无需此类信息）。
//
// Yarn Berry（2.x 及以上新版本）使用标准 YAML 语法且文件结构不同，
// 后续可单独增加分支逻辑进行适配解析。
func ParseYarnLock(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var (
		specs        []Spec
		pendingNames []string
		seen         = make(map[string]struct{})
	)
	for scanner.Scan() {
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			pendingNames = nil
			continue
		}
		// 块标题：以 `:` 结尾的一行，包含一个或多个由 `, ` 分隔的 `<name>@<range>`>` 键。
		if strings.HasSuffix(line, ":") && !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			pendingNames = parseYarnHeaderNames(strings.TrimSuffix(line, ":"))
			continue
		}
		// 在当前代码块中提取版本信息行
		if strings.HasPrefix(line, "version ") {
			version := strings.Trim(strings.TrimPrefix(line, "version "), `"`)
			if version == "" || len(pendingNames) == 0 {
				continue
			}
			for _, name := range pendingNames {
				key := name + "@" + version
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				specs = append(specs, Spec{
					Ecosystem: "npm",
					Path:      name,
					Version:   version,
				})
			}
			pendingNames = nil
		}
	}
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].Path != specs[j].Path {
			return specs[i].Path < specs[j].Path
		}
		return specs[i].Version < specs[j].Version
	})
	return specs
}

// parseYarnHeaderNames 解析 Yarn v1 锁文件的区块头部，提取其中的包名列表
// 头部由多个 <包名>@<版本范围> 格式的条目组成，条目之间以英文逗号+空格分隔。
// 内容支持带双引号包裹的作用域包、普通包名两种形式。
// 自动剔除尾部 @+版本范围后缀，并对重复包名去重；
// 例如 lodash@^4.0.0, lodash@^4.17.0 最终仅返回单个 lodash
func parseYarnHeaderNames(header string) []string {
	parts := strings.Split(header, ", ")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p == "" {
			continue
		}
		// 查找版本分隔符 @，注意区分作用域前缀 @：
		// 首字符为 @ 代表作用域包，需跳过首位再查找版本分隔符
		var atIdx int
		if strings.HasPrefix(p, "@") {
			// scoped: 作用域包：跳过开头的 @，再查找下一个 @
			atIdx = strings.Index(p[1:], "@")
			if atIdx >= 0 {
				atIdx++
			}
		} else {
			atIdx = strings.Index(p, "@")
		}
		if atIdx < 0 {
			continue
		}
		name := p[:atIdx]
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}
