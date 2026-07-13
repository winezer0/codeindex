// Package django 提供 Django 框架路由契约提取功能。
package django

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// DjangoExtractor 检测 Django URL patterns 路由定义。
type DjangoExtractor struct{}

var _ contracts2.Extractor = (*DjangoExtractor)(nil)

// urlpatterns 声明检测
var urlpatternsRe = regexp.MustCompile(`(?m)urlpatterns\s*=\s*\[`)

// 行首路由类型检测
var routeTypeRe = regexp.MustCompile(`^\s*(path|re_path)\s*\(`)

// include() 行检测
var includeLineRe = regexp.MustCompile(`^\s*path\s*\(\s*['"]([^'"]+)['"]\s*,\s*include\s*\(`)

// 类视图检测
var classViewRe = regexp.MustCompile(`\.as_view\s*\(\s*\)`)

// 路径转换器标准化: <int:id> → {id}, <str:slug> → {slug}
var pathConverterRe = regexp.MustCompile(`<\w+:(\w+)>`)

// Django 4.0+ 无类型参数: <arg> → {arg}
var pathSimpleArgRe = regexp.MustCompile(`<(\w+)>`)

// 正则命名组参数: (?P<name>...) → {name}
var regexNamedGroupRe = regexp.MustCompile(`\(\?P<(\w+)>[^)]*\)`)

// SupportedLanguages 返回支持的语言列表。
func (e *DjangoExtractor) SupportedLanguages() []string {
	return []string{"python"}
}

// Extract 扫描 Django URL patterns 并返回契约。
func (e *DjangoExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	if !urlpatternsRe.Match(src) {
		return nil
	}

	var out []contracts2.Contract
	lines := strings.Split(string(src), "\n")

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !routeTypeRe.MatchString(trimmed) {
			continue
		}

		// 优先处理 include 行
		if strings.Contains(trimmed, "include(") && strings.HasPrefix(trimmed, "path") {
			if c := extractInclude(line, filePath, i+1); c != nil {
				out = append(out, c...)
			}
			continue
		}

		// 处理 path/re_path 行
		if c := parseRouteLine(line, filePath, i+1); c != nil {
			out = append(out, c...)
		}
	}

	return out
}

// parseRouteLine 从单行解析 path/re_path 路由定义。
func parseRouteLine(line, filePath string, lineNum int) []contracts2.Contract {
	trimmed := strings.TrimSpace(line)

	routeType := "path"
	if strings.HasPrefix(trimmed, "re_path") {
		routeType = "re_path"
	}

	parenIdx := strings.Index(trimmed, "(")
	if parenIdx < 0 {
		return nil
	}

	inner, ok := extractBalanced(trimmed, parenIdx)
	if !ok {
		return nil
	}

	rawPath, handler := splitRouteArgs(inner, routeType)
	if rawPath == "" {
		return nil
	}

	normPath := rawPath
	confidence := 0.9
	if routeType == "re_path" {
		normPath = normalizeRegexPath(rawPath)
		confidence = 0.85
	} else {
		normPath = normalizeDjangoPath(rawPath)
	}

	method := "GET"
	if classViewRe.MatchString(handler) {
		method = "ANY"
	}

	contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
	return []contracts2.Contract{{
		ID:        contractID,
		Type:      contracts2.ContractHTTP,
		Role:      contracts2.RoleProvider,
		FilePath:  filePath,
		Line:      lineNum,
		Meta: map[string]any{
			"path":      normPath,
			"method":    method,
			"framework": "django",
			"language":  "python",
			"handler":   handler,
		},
		Confidence: confidence,
	}}
}

// extractBalanced 从 openParenIdx 位置的 '(' 开始提取匹配的括号内容。
func extractBalanced(s string, openParenIdx int) (string, bool) {
	if openParenIdx >= len(s) || s[openParenIdx] != '(' {
		return "", false
	}
	depth := 0
	for i := openParenIdx; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[openParenIdx+1 : i], true
			}
		}
	}
	return "", false
}

// splitRouteArgs 将 path/re_path 的括号内内容分割为路径和 handler。
func splitRouteArgs(inner, routeType string) (rawPath, handler string) {
	content := strings.TrimSpace(inner)
	if routeType == "re_path" && (strings.HasPrefix(content, "r'") || strings.HasPrefix(content, `r"`)) {
		content = content[1:]
	}

	if len(content) == 0 {
		return "", ""
	}

	quoteChar := content[0]
	if quoteChar != '\'' && quoteChar != '"' {
		return "", ""
	}

	inEscape := false
	pathEnd := -1
	for i := 1; i < len(content); i++ {
		c := content[i]
		if inEscape {
			inEscape = false
			continue
		}
		if c == '\\' {
			inEscape = true
			continue
		}
		if c == quoteChar {
			pathEnd = i
			break
		}
	}

	if pathEnd < 0 {
		return "", ""
	}

	rawPath = content[1:pathEnd]

	rest := content[pathEnd+1:]
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, ",") {
		return rawPath, ""
	}
	handler = strings.TrimSpace(rest[1:])

	return rawPath, handler
}

// extractInclude 从单行提取 include 契约。
func extractInclude(line, filePath string, lineNum int) []contracts2.Contract {
	normPath := ""
	if m := includeLineRe.FindStringSubmatch(line); m != nil {
		normPath = contracts2.NormalizeHTTPPath(m[1])
	}
	if normPath == "" {
		return nil
	}

	contractID := contracts2.MakeContractID(contracts2.ContractHTTP, "INCLUDE "+normPath, "INCLUDE", "", normPath)
	return []contracts2.Contract{{
		ID:        contractID,
		Type:      contracts2.ContractHTTP,
		Role:      contracts2.RoleProvider,
		FilePath:  filePath,
		Line:      lineNum,
		Meta: map[string]any{
			"path":      normPath,
			"method":    "INCLUDE",
			"framework": "django",
			"language":  "python",
			"handler":   "include",
		},
		Confidence: 0.8,
	}}
}

// normalizeDjangoPath 将 Django 路径转换为标准 REST 路径格式。
func normalizeDjangoPath(raw string) string {
	result := pathConverterRe.ReplaceAllString(raw, "{$1}")
	result = pathSimpleArgRe.ReplaceAllString(result, "{$1}")
	return contracts2.NormalizeHTTPPath(result)
}

// normalizeRegexPath 将 Django re_path 正则路径转换为标准 REST 路径格式。
// 提取命名组 (?P<name>...) 作为 {name}, 其余 regex 元字符全部清除。
func normalizeRegexPath(raw string) string {
	result := regexNamedGroupRe.ReplaceAllString(raw, "{$1}")
	// 移除剩余 regex 元字符 (括号、量词、锚点、转义序列等), 保留 { }
	result = regexp.MustCompile(`[\\[\]()+*?|^$.]`).ReplaceAllString(result, "")
	result = regexp.MustCompile(`\\[a-zA-Z]`).ReplaceAllString(result, "")
	result = strings.Trim(result, "/")
	if result == "" {
		return "/"
	}
	return "/" + result
}


func init() {
	contracts2.RegisterExtractor(&DjangoExtractor{})
}
