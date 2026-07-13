// Package shape 提供 TypeScript interface/type 字段提取功能。
package shape

import (
	"fmt"
	"regexp"
	"strings"
)

// TSShapeExtractor 从 TypeScript 源码中提取 interface/type 字段。
type TSShapeExtractor struct{}

var _ ShapeExtractor = (*TSShapeExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *TSShapeExtractor) SupportedLanguages() []string {
	return []string{"typescript"}
}

// tsDeclRe 匹配 interface/type 声明。
var tsDeclRe = regexp.MustCompile(`(?:interface|type)\s+(\w+)\s*(?:=\s*)?\{`)

// tsFieldRe 匹配字段声明：name?: type。
var tsFieldRe = regexp.MustCompile(`(\w+)(\?)?\s*:\s*([^,;\n]+)`)

// commentRe 匹配单行注释。
var commentRe = regexp.MustCompile(`/\*\*\s*(.*?)\s*\*/`)

// ExtractFields 从 TypeScript 源码中提取指定 interface/type 的字段列表。
func (e *TSShapeExtractor) ExtractFields(src []byte, structName string) ([]ShapeField, error) {
	text := string(src)
	lines := strings.Split(text, "\n")

	declLine := -1
	for i, line := range lines {
		m := tsDeclRe.FindStringSubmatch(line)
		if m != nil && m[1] == structName {
			declLine = i
			break
		}
	}
	if declLine == -1 {
		return nil, fmt.Errorf("type/interface %s not found", structName)
	}

	var fields []ShapeField
	var lastComment string

	for i := declLine + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "}" || strings.HasPrefix(line, "}") {
			break
		}
		if line == "" {
			continue
		}

		// 收集注释
		if cm := commentRe.FindStringSubmatch(line); cm != nil {
			lastComment = cm[1]
			continue
		}

		m := tsFieldRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		sf := &ShapeField{
			Name:     m[1],
			Type:     strings.TrimSpace(m[3]),
			Required: true,
		}

		// name? → optional
		if m[2] == "?" {
			sf.Required = false
		}

		// type[] → repeated
		if strings.HasSuffix(sf.Type, "[]") {
			sf.Repeated = true
		}

		if lastComment != "" {
			sf.Comment = lastComment
			lastComment = ""
		}

		fields = append(fields, *sf)
	}

	return fields, nil
}
