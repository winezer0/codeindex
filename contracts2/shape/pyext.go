// Package shape 提供 Python dataclass/Pydantic 字段提取功能。
package shape

import (
	"fmt"
	"regexp"
	"strings"
)

// PyShapeExtractor 从 Python 源码中提取 dataclass/Pydantic 字段。
type PyShapeExtractor struct{}

var _ ShapeExtractor = (*PyShapeExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *PyShapeExtractor) SupportedLanguages() []string {
	return []string{"python"}
}

// pyClassRe 匹配 dataclass/Pydantic class 声明。
var pyClassRe = regexp.MustCompile(`class\s+(\w+)\s*(?:\((?:BaseModel|object)\))?\s*:`)

// pyFieldRe 匹配字段声明：name: type。
var pyFieldRe = regexp.MustCompile(`^\s+(\w+)\s*:\s*([^\n#=]+)`)

// pyDecoratorRe 匹配 decorator。
var pyDecoratorRe = regexp.MustCompile(`(?m)^\s*@(dataclass|BaseModel)`)

// hasClassOrDecorator 检查源码是否含 dataclass/Pydantic 标记。
func hasClassOrDecorator(text string) bool {
	return pyDecoratorRe.MatchString(text) || strings.Contains(text, "BaseModel")
}

// ExtractFields 从 Python 源码中提取指定 class 的字段列表。
func (e *PyShapeExtractor) ExtractFields(src []byte, structName string) ([]ShapeField, error) {
	text := string(src)
	lines := strings.Split(text, "\n")

	if !hasClassOrDecorator(text) {
		return nil, fmt.Errorf("no dataclass/BaseModel decorator found")
	}

	classLine := -1
	for i, line := range lines {
		m := pyClassRe.FindStringSubmatch(line)
		if m != nil && m[1] == structName {
			classLine = i
			break
		}
	}
	if classLine == -1 {
		return nil, fmt.Errorf("class %s not found", structName)
	}

	// 计算 class 声明行的缩进作为边界
	classIndent := len(lines[classLine]) - len(strings.TrimLeft(lines[classLine], " "))

	var fields []ShapeField

	for i := classLine + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// 空行跳过
		if trimmed == "" {
			continue
		}

		// 计算缩进
		indent := len(line) - len(strings.TrimLeft(line, " "))

		// 缩进小于等于 class 声明，说明已出 class 体
		if indent <= classIndent {
			break
		}

		// 跳过 decorator 和注解行
		if strings.HasPrefix(trimmed, "@") || strings.HasPrefix(trimmed, "class ") {
			continue
		}

		m := pyFieldRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		fieldType := strings.TrimSpace(m[2])
		sf := &ShapeField{
			Name:     m[1],
			Type:     fieldType,
			Required: true,
		}

		// Optional[type] not required
		if strings.HasPrefix(fieldType, "Optional[") {
			sf.Required = false
		}

		// List[type] repeated
		if strings.HasPrefix(fieldType, "List[") {
			sf.Repeated = true
		}

		fields = append(fields, *sf)
	}

	return fields, nil
}
