// Package expressobj 提供 Express/Fastify/Hapi 对象路由契约提取功能。
package expressobj

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// ExpressObjExtractor 检测 Express 链式路由与 Fastify/Hapi 对象路由模式。
type ExpressObjExtractor struct{}

var _ contracts2.Extractor = (*ExpressObjExtractor)(nil)

// SupportedLanguages 返回此提取器支持的语言集合。
func (e *ExpressObjExtractor) SupportedLanguages() []string {
	return []string{"javascript", "typescript"}
}

// 正则模式定义
var (
	// expressRouteRe 匹配 .route('path') 或 .route("path")
	expressRouteRe = regexp.MustCompile(`\.route\s*\(\s*['"]([^'"]+)['"]\)`)
	// chainMethodRe 匹配链式方法调用 .get( .post( .put( .delete( 等
	chainMethodRe = regexp.MustCompile(`\.(get|post|put|delete|patch|head|options|all)\s*\(`)
	// objMethodRe 匹配对象路由中的 method 字段
	objMethodRe = regexp.MustCompile(`method\s*:\s*\[?\s*['"]?(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)['"]?\s*,?\s*\]?`)
	// objURLRe 匹配对象路由中的 url 字段
	objURLRe = regexp.MustCompile(`url\s*:\s*['"]([^'"]+)['"]`)
	// httpMethodValueRe 用于从 method 数组中提取所有 HTTP 方法值
	httpMethodValueRe = regexp.MustCompile(`['"]?(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)['"]?`)
)

// Extract 扫描源码中路由定义并返回 HTTP 契约列表。
func (e *ExpressObjExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
	if lang == "" {
		return nil
	}

	text := string(src)
	lines := strings.Split(text, "\n")

	var out []contracts2.Contract

	for i, line := range lines {
		lineNum := i + 1

		// Express 链式路由: app.route('path').get(fn).post(fn)
		if pathMatch := expressRouteRe.FindStringSubmatch(line); pathMatch != nil {
			path := contracts2.NormalizeHTTPPath(pathMatch[1])
			framework := detectFramework(line)
			for _, mm := range chainMethodRe.FindAllStringSubmatch(line, -1) {
				method := strings.ToUpper(mm[1])
				out = append(out, buildContract(filePath, lineNum, path, method, framework, lang))
			}
		}

		// Fastify/Hapi 对象路由: { method: 'GET', url: '/path', handler: fn }
		if objMethodRe.MatchString(line) {
			if urlMatch := objURLRe.FindStringSubmatch(line); urlMatch != nil {
				path := contracts2.NormalizeHTTPPath(urlMatch[1])
				framework := detectFramework(line)
				for _, mm := range httpMethodValueRe.FindAllStringSubmatch(line, -1) {
					method := strings.ToUpper(mm[1])
					out = append(out, buildContract(filePath, lineNum, path, method, framework, lang))
				}
			}
		}
	}

	return out
}

// buildContract 构造单个 HTTP 路由契约。
func buildContract(filePath string, line int, path, method, framework, lang string) contracts2.Contract {
	contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+path, method, "", path)
	return contracts2.Contract{
		ID:         contractID,
		Type:       contracts2.ContractHTTP,
		Role:       contracts2.RoleProvider,
		FilePath:   filePath,
		Line:       line,
		Meta:       map[string]any{"path": path, "method": method, "framework": framework, "language": lang},
		Confidence: 0.9,
	}
}

// detectLanguage 根据文件扩展名判断语言类型。
func detectLanguage(filePath string) string {
	switch {
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"):
		return "typescript"
	case strings.HasSuffix(filePath, ".js"), strings.HasSuffix(filePath, ".jsx"):
		return "javascript"
	}
	return ""
}

// detectFramework 根据代码上下文判断 Web 框架类型。
func detectFramework(line string) string {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "fastify") {
		return "fastify"
	}
	if strings.Contains(lower, "hapi") {
		return "hapi"
	}
	if strings.Contains(line, "server.route") {
		return "fastify"
	}
	return "express"
}
