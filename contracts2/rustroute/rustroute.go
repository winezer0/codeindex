// Package rustroute 提供 Rust Web 框架路由契约提取功能。
package rustroute

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// RustExtractor 检测 Axum 和 Actix 路由定义。
type RustExtractor struct{}

var _ contracts2.Extractor = (*RustExtractor)(nil)

// Axum: .route("path", handler) 或 .route("path", get(h1).post(h2))
var axumRouteRe = regexp.MustCompile(`\.route\s*\(\s*["']([^"']+)["']`)

// Actix: web::resource("path") 或 web::resource("path").route(...)
var actixResourceRe = regexp.MustCompile(`web::resource\s*\(\s*["']([^"']+)["']`)

// Actix scope: web::scope("prefix")
var actixScopeRe = regexp.MustCompile(`web::scope\s*\(\s*["']([^"']+)["']`)

// 方法提取: get(post) → GET, post(create) → POST 等
var httpMethodRe = regexp.MustCompile(`(get|post|put|delete|patch|head|options)\s*\(`)

// SupportedLanguages 返回支持的语言列表。
func (e *RustExtractor) SupportedLanguages() []string {
	return []string{"rust"}
}

// Extract 扫描 Rust 源码中的 Axum/Actix 路由模式并返回契约。
func (e *RustExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	text := string(src)
	var out []contracts2.Contract

	out = append(out, extractAxumRoutes(text, filePath)...)
	out = append(out, extractActixRoutes(text, filePath)...)

	return out
}

// extractAxumRoutes 提取 Axum 框架的路由定义。
func extractAxumRoutes(text, filePath string) []contracts2.Contract {
	var out []contracts2.Contract
	lines := strings.Split(text, "\n")

	for lineNum, line := range lines {
		matches := axumRouteRe.FindAllStringSubmatch(line, -1)
		for _, m := range matches {
			path := contracts2.NormalizeHTTPPath(m[1])
			method := extractAxumMethod(line)
			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+path, method, "", path)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractHTTP,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Line:      lineNum + 1,
				Meta:      map[string]any{"path": path, "method": method, "framework": "axum", "language": "rust"},
				Confidence: 0.85,
			})
		}
	}
	return out
}

// extractAxumMethod 从 Axum 路由行中提取 HTTP 方法。
func extractAxumMethod(line string) string {
	methods := httpMethodRe.FindAllString(line, -1)
	if len(methods) == 0 {
		return "GET"
	}
	// 取第一个方法作为主方法
	first := strings.ToLower(strings.TrimSuffix(methods[0], "("))
	return strings.ToUpper(first)
}

// extractActixRoutes 提取 Actix 框架的路由定义。
func extractActixRoutes(text, filePath string) []contracts2.Contract {
	var out []contracts2.Contract
	lines := strings.Split(text, "\n")
	currentScope := ""

	for lineNum, line := range lines {
		// 检测 scope
		if scopeMatches := actixScopeRe.FindStringSubmatch(line); scopeMatches != nil {
			prefix := contracts2.NormalizeHTTPPath(scopeMatches[1])
			currentScope = prefix
			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, "SCOPE "+prefix, "SCOPE", "", prefix)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractHTTP,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Line:      lineNum + 1,
				Meta:      map[string]any{"path": prefix, "method": "SCOPE", "framework": "actix", "language": "rust"},
				Confidence: 0.85,
			})
			continue
		}

		// 检测 resource
		resourceMatches := actixResourceRe.FindAllStringSubmatch(line, -1)
		for _, m := range resourceMatches {
			rawPath := m[1]
			if currentScope != "" {
				rawPath = currentScope + "/" + strings.TrimPrefix(rawPath, "/")
			}
			path := contracts2.NormalizeHTTPPath(rawPath)
			method := extractActixMethod(line)
			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+path, method, "", path)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractHTTP,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Line:      lineNum + 1,
				Meta:      map[string]any{"path": path, "method": method, "framework": "actix", "language": "rust"},
				Confidence: 0.85,
			})
		}
	}
	return out
}

// extractActixMethod 从 Actix 路由行中提取 HTTP 方法。
func extractActixMethod(line string) string {
	// 匹配 web::get(), web::post() 等
	actixMethodRe := regexp.MustCompile(`web::(get|post|put|delete|patch|head|options)\s*\(`)
	if m := actixMethodRe.FindStringSubmatch(line); m != nil {
		return strings.ToUpper(m[1])
	}
	// 检查行内是否有 .get() 或 .post() 等方法调用
	if m := httpMethodRe.FindStringSubmatch(line); m != nil {
		return strings.ToUpper(m[1])
	}
	return "GET"
}


func init() {
	contracts2.RegisterExtractor(&RustExtractor{})
}
