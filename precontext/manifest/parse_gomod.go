package manifest

import (
	"bufio"
	"bytes"
	"strings"
)

// ParseGoMod 解析 go.mod 文件内容，将每条依赖解析为 Spec 结构体并返回集合
// 支持解析三种常见语法形式：
// 1. 单行依赖：require github.com/foo/bar v1.0.0
// 2. 块级分组依赖：require ( ... )
// 3. 路径替换规则：replace github.com/foo/bar => ./local/bar
//
// 自动识别 // indirect 标记并赋值到对应依赖项；忽略注释与空行
// 容错机制：文件存在语法错误时仍返回已解析出的有效内容
// 索引器采用尽力解析策略，不会因 go.mod 格式异常终止整体流程
func ParseGoMod(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var specs []Spec
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	inRequire := false
	inReplace := false
	lineNum := 0
	replaces := map[string]string{}
	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		// Block markers.
		switch {
		case strings.HasPrefix(line, "require ("):
			inRequire = true
			continue
		case strings.HasPrefix(line, "replace ("):
			inReplace = true
			continue
		case line == ")":
			inRequire = false
			inReplace = false
			continue
		}
		// 优先收集所有 replace 替换规则，后续根据模块路径匹配，
		// 将替换路径回填至对应 require 依赖项的 Spec 结构体中。
		// 同时支持单行写法与块级分组写法。
		if strings.HasPrefix(line, "replace ") || inReplace {
			from, to := parseReplace(line)
			if from != "" {
				replaces[from] = to
			}
			continue
		}
		// Require directives.
		var modulePath, version string
		var directiveLine = lineNum
		switch {
		case strings.HasPrefix(line, "require ") && !strings.Contains(line, "("):
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				modulePath = parts[1]
				version = parts[2]
			}
		case inRequire:
			parts := strings.Fields(line)
			if len(parts) >= 2 && strings.Contains(parts[0], "/") {
				modulePath = parts[0]
				version = parts[1]
			}
		}
		if modulePath == "" {
			continue
		}
		spec := Spec{
			Ecosystem: "go",
			Path:      modulePath,
			Version:   version,
			Indirect:  strings.Contains(raw, "// indirect"),
			Line:      directiveLine,
		}
		specs = append(specs, spec)
	}
	// 统一为匹配的依赖项回填替换目标路径
	// 采用全文件遍历完成后再统一处理的方式，保证即便 replace 规则写在 require 声明之后，也能正常关联绑定
	for i := range specs {
		if to, ok := replaces[specs[i].Path]; ok {
			specs[i].Replace = to
		}
	}
	return specs
}

// parseReplace 从模块替换指令行中提取原模块路径与目标模块路径。
// 若该行不符合 `原路径 [版本] => 目标路径 [版本]` 标准格式，则返回空字符串。
// 解析时忽略替换指令中的版本信息，该部分内容无法补充有效图谱信息，
// 依赖相关版本已由引用指令统一维护。
func parseReplace(line string) (from, to string) {
	line = strings.TrimPrefix(line, "replace ")
	idx := strings.Index(line, "=>")
	if idx < 0 {
		return "", ""
	}
	left := strings.TrimSpace(line[:idx])
	right := strings.TrimSpace(line[idx+2:])
	if left == "" || right == "" {
		return "", ""
	}
	// Drop optional version on the from side (`module v1.x => target`).
	if parts := strings.Fields(left); len(parts) > 0 {
		left = parts[0]
	}
	if parts := strings.Fields(right); len(parts) > 0 {
		right = parts[0]
	}
	return left, right
}
