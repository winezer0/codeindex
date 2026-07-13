// Package aspnet 提供 ASP.NET 框架路由契约提取功能。
package aspnet

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// AspNetExtractor 检测 ASP.NET 路由定义。
type AspNetExtractor struct{}

var _ contracts2.Extractor = (*AspNetExtractor)(nil)

// Attribute routing: [HttpGet("path")], [HttpPost], [HttpPut("{id}")]
var aspnetAttrRe = regexp.MustCompile(`\[(HttpGet|HttpPost|HttpPut|HttpDelete|HttpPatch|HttpOptions|HttpHead)\s*\(\s*["']?([^"')]+)?["']?`)

// Route prefix: [Route("prefix")]
var aspnetRouteRe = regexp.MustCompile(`\[Route\s*\(\s*["']([^"']+)["']`)

// Minimal API: app.MapGet("path", ...)
var aspnetMinimalRe = regexp.MustCompile(`app\.(MapGet|MapPost|MapPut|MapDelete|MapPatch|MapMethods|Map)\s*\(\s*["']([^"']+)["']`)

// SupportedLanguages 返回支持的语言列表。
func (e *AspNetExtractor) SupportedLanguages() []string {
	return []string{"csharp"}
}

// Extract 扫描 ASP.NET 路由定义并返回契约。
func (e *AspNetExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	var out []contracts2.Contract
	lines := strings.Split(string(src), "\n")

	var classPrefix string
	var controllerName string

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// class-level [Route("prefix")]
		if m := aspnetRouteRe.FindStringSubmatch(trimmed); m != nil {
			classPrefix = m[1]
			// If prefix contains [controller], resolve from controller class name below
			if strings.Contains(classPrefix, "[controller]") && controllerName != "" {
				classPrefix = strings.ReplaceAll(classPrefix, "[controller]", strings.TrimSuffix(controllerName, "Controller"))
			}
			continue
		}

		// Detect controller class declaration
		if className := extractControllerClass(trimmed); className != "" {
			controllerName = className
			// Re-resolve prefix if it was set before class name
			if classPrefix != "" && strings.Contains(classPrefix, "[controller]") {
				classPrefix = strings.ReplaceAll(classPrefix, "[controller]", strings.TrimSuffix(controllerName, "Controller"))
			}
			continue
		}

		// Attribute routing: [HttpGet("path")]
		if m := aspnetAttrRe.FindStringSubmatch(trimmed); m != nil {
			method := attrToHTTPMethod(m[1])
			path := m[2]
			fullPath := joinRoute(classPrefix, path)
			normPath := contracts2.NormalizeHTTPPath(fullPath)

			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractHTTP,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Line:      i + 1,
				Meta: map[string]any{
					"path":      normPath,
					"method":    method,
					"framework": "aspnet",
					"language":  "csharp",
				},
				Confidence: 0.9,
			})
			continue
		}

		// Minimal API: app.MapGet("path", ...)
		if m := aspnetMinimalRe.FindStringSubmatch(trimmed); m != nil {
			method := mapToHTTPMethod(m[1])
			path := m[2]
			normPath := contracts2.NormalizeHTTPPath(path)

			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
			out = append(out, contracts2.Contract{
				ID:        contractID,
				Type:      contracts2.ContractHTTP,
				Role:      contracts2.RoleProvider,
				FilePath:  filePath,
				Line:      i + 1,
				Meta: map[string]any{
					"path":      normPath,
					"method":    method,
					"framework": "aspnet",
					"language":  "csharp",
				},
				Confidence: 0.9,
			})
		}
	}

	return out
}

// extractControllerClass 从类声明中提取控制器类名。
var aspnetControllerRe = regexp.MustCompile(`class\s+(\w+Controller)\b`)

func extractControllerClass(line string) string {
	if !strings.Contains(line, "class") || !strings.Contains(line, "Controller") {
		return ""
	}
	if m := aspnetControllerRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

// attrToHTTPMethod 将 ASP.NET HTTP 属性名转换为 HTTP 方法。
func attrToHTTPMethod(attr string) string {
	switch attr {
	case "HttpGet":
		return "GET"
	case "HttpPost":
		return "POST"
	case "HttpPut":
		return "PUT"
	case "HttpDelete":
		return "DELETE"
	case "HttpPatch":
		return "PATCH"
	case "HttpOptions":
		return "OPTIONS"
	case "HttpHead":
		return "HEAD"
	}
	return "GET"
}

// mapToHTTPMethod 将 Minimal API Map 方法名转换为 HTTP 方法。
func mapToHTTPMethod(mapMethod string) string {
	switch mapMethod {
	case "MapGet":
		return "GET"
	case "MapPost":
		return "POST"
	case "MapPut":
		return "PUT"
	case "MapDelete":
		return "DELETE"
	case "MapPatch":
		return "PATCH"
	case "MapMethods":
		return "ANY"
	case "Map":
		return "ANY"
	}
	return "ANY"
}

// joinRoute 拼接类级前缀和方法级路径。
func joinRoute(prefix, path string) string {
	if prefix == "" {
		return path
	}
	prefix = strings.TrimSuffix(prefix, "/")
	path = strings.TrimPrefix(path, "/")
	return prefix + "/" + path
}


func init() {
	contracts2.RegisterExtractor(&AspNetExtractor{})
}
