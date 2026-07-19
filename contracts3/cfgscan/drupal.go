// Package drupal 提供 Drupal 框架 routing.yml 路由契约提取功能。
package cfgscan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// DrupalExtractor 检测 Drupal routing.yml 中的路由定义。
type DrupalExtractor struct{}

var _ contracts3.Extractor = (*DrupalExtractor)(nil)

// 路由名称 + path 行匹配。
var drupalRouteRe = regexp.MustCompile(`(?m)^(\w+):\s*\n\s+path:\s*['"]([^'"]+)['"]`)

// HTTP methods 行匹配。
var drupalMethodsRe = regexp.MustCompile(`methods:\s*\[([^\]]+)\]`)

// Controller 行匹配。
var drupalControllerRe = regexp.MustCompile(`_controller:\s*['"]([^'"]+)['"]`)

// SupportedLanguages 返回支持的语言列表。
func (e *DrupalExtractor) SupportedLanguages() []string {
	return []string{"php"}
}

// Extract 扫描 Drupal routing.yml 中的路由定义并返回契约。
func (e *DrupalExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	if !strings.Contains(filePath, ".routing.yml") {
		return nil
	}

	var out []contracts3.Contract
	text := string(src)

	for _, m := range drupalRouteRe.FindAllStringSubmatchIndex(text, -1) {
		routeName := text[m[2]:m[3]]
		path := text[m[4]:m[5]]

		method := findMethod(text, m[0])
		ctrl := findController(text, m[0])

		contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID(method, path)
		meta := map[string]any{
			"path":       canonicalPath,
			"method":     method,
			"controller": ctrl,
			"framework":  "drupal",
			"language":   "php",
			"route_name": routeName,
		}
		if len(paramNames) > 0 {
			meta[basetypes.MetaPathParams] = paramNames
		}
		out = append(out, contracts3.Contract{
			ID:         contractID,
			Type:       contracts3.ContractHTTP,
			Role:       contracts3.RoleProvider,
			FilePath:   filePath,
			Meta:       meta,
			Confidence: 0.95,
		})
	}

	return out
}

// findController 浠庤矾鐢卞畾涔夌殑鍚庣画鏂囨湰涓彁鍙?controller銆?
func findController(text string, routeStart int) string {
	segment := text[routeStart:]
	if m := drupalControllerRe.FindStringSubmatchIndex(segment); m != nil {
		return segment[m[2]:m[3]]
	}
	return ""
}

// findMethod 浠庤矾鐢卞畾涔夌殑鍚庣画鏂囨湰涓彁鍙?HTTP method銆?
func findMethod(text string, routeStart int) string {
	segment := text[routeStart:]
	if m := drupalMethodsRe.FindStringSubmatchIndex(segment); m != nil {
		methods := strings.ToUpper(segment[m[2]:m[3]])
		parts := strings.Split(methods, ",")
		for _, p := range parts {
			trimmed := strings.TrimSpace(p)
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return "GET"
}

func init() {
	contracts3.RegisterExtractor(&DrupalExtractor{})
}
