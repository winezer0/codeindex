package manifest

import (
	"bufio"
	"bytes"
	"strings"
)

// ParseRequirementsTxt 解析 Pip 依赖清单文件 requirements.txt，
// 过滤掉注释行与空行，将每一条有效依赖项转换为 Spec 结构体。
// 每行内容均按照 PEP 508 依赖规范进行解析；
// 包含 -r other.txt 引入外部文件、-e . 可编辑安装等指令的行会直接忽略，
// 这类内容属于安装模式指令，并非实际依赖声明。
//
// 后续可扩展实现递归解析 -r 引入的外部依赖文件，
// 目前仅解析当前单个文件，已能覆盖绝大多数常规使用场景。
func ParseRequirementsTxt(source []byte) []Spec {
	if len(source) == 0 {
		return nil
	}
	var specs []Spec
	scanner := bufio.NewScanner(bytes.NewReader(source))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Drop trailing inline comment.
		if i := strings.Index(line, "#"); i > 0 {
			line = strings.TrimSpace(line[:i])
		}
		if strings.HasPrefix(line, "-") {
			// `-r`, `-e`, `--index-url`, etc. — skip.
			continue
		}
		name, version := splitPEP508(line)
		if name == "" {
			continue
		}
		specs = append(specs, Spec{
			Ecosystem: "pypi",
			Path:      name,
			Version:   version,
		})
	}
	return specs
}
