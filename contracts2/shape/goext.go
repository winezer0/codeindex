// Package shape 提供 Go 语言结构体字段提取功能。
package shape

import (
	"fmt"
	"regexp"
	"strings"
)

// GoShapeExtractor 从 Go 源码中提取 struct 字段。
type GoShapeExtractor struct{}

var _ ShapeExtractor = (*GoShapeExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *GoShapeExtractor) SupportedLanguages() []string {
	return []string{"go"}
}

// structDeclRe 匹配 struct 声明。
var structDeclRe = regexp.MustCompile(`type\s+(\w+)\s+struct\s*\{`)

// fieldRe 匹配字段行：name `json:"tag"` 或 name `json:"tag,omitempty"`。
var fieldRe = regexp.MustCompile("(\\w+)\\s+(\\*?[\\w\\[\\]]+)\\s*`json:\"([^\"]+)\"[^`]*`")

// bareFieldRe 匹配无 tag 的字段行。
var bareFieldRe = regexp.MustCompile(`(\w+)\s+(\*?[\w\[\]]+)\s*$`)

// ExtractFields 从 Go 源码中提取指定 struct 的字段列表。
func (e *GoShapeExtractor) ExtractFields(src []byte, structName string) ([]ShapeField, error) {
	text := string(src)
	lines := strings.Split(text, "\n")

	// 定位 struct 定义起始行
	structLine := -1
	for i, line := range lines {
		m := structDeclRe.FindStringSubmatch(line)
		if m != nil && m[1] == structName {
			structLine = i
			break
		}
	}
	if structLine == -1 {
		return nil, fmt.Errorf("struct %s not found", structName)
	}

	var fields []ShapeField
	// 从 struct 下一行开始扫描直到闭合 brace
	for i := structLine + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "}" || strings.HasPrefix(line, "}") {
			break
		}
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		sf := parseGoField(line)
		if sf != nil {
			fields = append(fields, *sf)
		}
	}

	return fields, nil
}

// parseGoField 解析单行 Go 字段声明。
func parseGoField(line string) *ShapeField {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}

	// 尝试匹配带 json tag 的字段
	if m := fieldRe.FindStringSubmatch(line); m != nil {
		return buildGoField(m[1], m[2], m[3])
	}

	// 尝试匹配无 tag 字段
	if m := bareFieldRe.FindStringSubmatch(line); m != nil {
		return buildGoField(m[1], m[2], "")
	}

	return nil
}

// buildGoField 根据字段名、类型、json tag 构造 ShapeField。
func buildGoField(name, typ, jsonTag string) *ShapeField {
	sf := &ShapeField{
		Name:     name,
		Type:     typ,
		JSONTag:  jsonTag,
		Required: true,
	}

	// []type → Repeated
	if strings.HasPrefix(typ, "[]") {
		sf.Repeated = true
	}

	// *type → Optional
	if strings.HasPrefix(typ, "*") {
		sf.Required = false
	}

	// json tag 含 omitempty → Optional
	if strings.Contains(jsonTag, "omitempty") {
		sf.Required = false
	}

	return sf
}
