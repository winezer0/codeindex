package manifest

import (
	"bufio"
	"bytes"
	"sort"
	"strings"
)

// ParsePnpmLock 解析 pnpm v6 及以上版本的锁文件 pnpm-lock.yaml
// 文件基于标准 YAML 格式，顶层 packages 节点下以 /包名@版本 作为键名。
// 解析后为每一条依赖生成 Spec 结构体，存储标准包名与对应版本信息。
//
// pnpm-lock.yaml 文件结构示例：
//
//	packages:
//	  /react@18.2.0:
//	    resolution: {...}
//	  /lodash@4.17.21:
//	    ...
//
// 本解析仅提取键名信息，忽略哈希校验值、间接依赖等冗余元数据，
// 这类数据对依赖图谱构建无作用。采用逐行扫描方式解析，
// 避免因深层嵌套结构受 YAML 解析库性能与行为影响。
func ParsePnpmLock(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var (
		specs      []Spec
		inPackages bool
		seen       = make(map[string]struct{})
	)
	for scanner.Scan() {
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// 顶层无缩进行：用于判定进入/退出 packages 区块
		// 非缩进行出现其他字段时，代表依赖区块结束
		if !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			inPackages = trimmed == "packages:"
			continue
		}
		if !inPackages {
			continue
		}

		// 依赖项头部固定为两个空格 + / 开头，过滤非依赖头部行
		// 每个软件包的块头像 `/<name>@<version>:`，精确缩进两个空格。子键更深。
		if !strings.HasPrefix(raw, "  /") {
			continue
		}
		key := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "/"), ":")
		key = strings.TrimSuffix(key, "(") // strip peer-suffix start when present

		// The version is the last `@` segment, accounting for
		// scoped packages (which start with `@scope/`).
		var atIdx int
		if strings.HasPrefix(key, "@") {
			atIdx = strings.LastIndex(key, "@")
		} else {
			atIdx = strings.Index(key, "@")
		}
		if atIdx <= 0 {
			continue
		}
		name := key[:atIdx]
		version := key[atIdx+1:]
		// Trim peer-dep suffix (`@types/node@20.11.5_typescript@5.3.3`).
		if i := strings.Index(version, "_"); i >= 0 {
			version = version[:i]
		}
		if name == "" || version == "" {
			continue
		}
		dedupKey := name + "@" + version
		if _, ok := seen[dedupKey]; ok {
			continue
		}
		seen[dedupKey] = struct{}{}
		specs = append(specs, Spec{
			Ecosystem: "npm",
			Path:      name,
			Version:   version,
		})
	}
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].Path != specs[j].Path {
			return specs[i].Path < specs[j].Path
		}
		return specs[i].Version < specs[j].Version
	})
	return specs
}
