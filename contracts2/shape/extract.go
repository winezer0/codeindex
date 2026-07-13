// Package shape 提供多语言复合类型结构提取功能。
package shape

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// ShapeExtractor 定义多语言字段提取器接口。
type ShapeExtractor interface {
	// ExtractFields 从源码中指定 struct 的字段列表。
	ExtractFields(src []byte, structName string) ([]ShapeField, error)
	// SupportedLanguages 返回此提取器支持的语言集合。
	SupportedLanguages() []string
}

var extractors = map[string]ShapeExtractor{}

func init() {
	RegisterShapeExtractor("go", &GoShapeExtractor{})
	RegisterShapeExtractor("typescript", &TSShapeExtractor{})
	RegisterShapeExtractor("python", &PyShapeExtractor{})
	RegisterShapeExtractor("java", &JavaShapeExtractor{})
}

// RegisterShapeExtractor 注册一个语言的字段提取器。
func RegisterShapeExtractor(lang string, ext ShapeExtractor) {
	extractors[lang] = ext
}

// ExtractShapeFromSource 根据文件路径分发到对应语言的提取器。
func ExtractShapeFromSource(filePath string, src []byte, structName string) ([]ShapeField, error) {
	lang := detectLanguage(filePath)
	ext, ok := extractors[lang]
	if !ok {
		return nil, fmt.Errorf("no extractor for language: %s", lang)
	}
	return ext.ExtractFields(src, structName)
}

// detectLanguage 根据文件扩展名推断语言。
func detectLanguage(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".py":
		return "python"
	case ".java":
		return "java"
	}
	return ""
}

var langSuffixes = map[string][]string{
	"go":         {".go"},
	"typescript": {".ts", ".tsx"},
	"python":     {".py"},
	"java":       {".java"},
}

// langBySuffix 根据后缀返回支持该语言的提取器列表。
func langBySuffix(filePath string) []string {
	var result []string
	for lang, suffixes := range langSuffixes {
		for _, suf := range suffixes {
			if strings.HasSuffix(filePath, suf) {
				result = append(result, lang)
				break
			}
		}
	}
	return result
}

// 确保 regexp 被使用（各子包正则引用入口）。
var _ = regexp.MustCompile
