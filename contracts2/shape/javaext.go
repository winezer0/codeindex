// Package shape 提供 Java 类字段提取功能。
package shape

import (
	"fmt"
	"regexp"
	"strings"
)

// JavaShapeExtractor 从 Java 源码中提取类字段。
type JavaShapeExtractor struct{}

var _ ShapeExtractor = (*JavaShapeExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *JavaShapeExtractor) SupportedLanguages() []string {
	return []string{"java"}
}

// javaClassRe 匹配 class 声明。
var javaClassRe = regexp.MustCompile(`class\s+(\w+)\s*\{`)

// javaFieldRe 匹配字段声明：type name;。
var javaFieldRe = regexp.MustCompile(`(?:private|public|protected)?\s*(\w+(?:<[^>]+>)?)\s+(\w+)\s*[;=]`)

// jsonPropRe 匹配 @JsonProperty("tag") 注解。
var jsonPropRe = regexp.MustCompile(`@JsonProperty\(\s*"([^"]+)"\s*\)`)

// ExtractFields 从 Java 源码中提取指定 class 的字段列表。
func (e *JavaShapeExtractor) ExtractFields(src []byte, structName string) ([]ShapeField, error) {
	text := string(src)
	lines := strings.Split(text, "\n")

	classLine := -1
	for i, line := range lines {
		m := javaClassRe.FindStringSubmatch(line)
		if m != nil && m[1] == structName {
			classLine = i
			break
		}
	}
	if classLine == -1 {
		return nil, fmt.Errorf("class %s not found", structName)
	}

	var fields []ShapeField

	for i := classLine + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "}" || strings.HasPrefix(line, "}") {
			break
		}
		if line == "" {
			continue
		}

		// 检查上一行是否有 @JsonProperty
		jsonTag := ""
		if i > 0 {
			if pm := jsonPropRe.FindStringSubmatch(strings.TrimSpace(lines[i-1])); pm != nil {
				jsonTag = pm[1]
			}
		}

		m := javaFieldRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		sf := &ShapeField{
			Name:     m[2],
			Type:     m[1],
			JSONTag:  jsonTag,
			Required: true,
		}

		// List<...> → repeated
		if strings.HasPrefix(m[1], "List<") {
			sf.Repeated = true
		}

		fields = append(fields, *sf)
	}

	return fields, nil
}
