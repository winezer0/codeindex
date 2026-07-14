// Package drupal 鎻愪緵 Drupal 妗嗘灦 routing.yml 璺敱濂戠害鎻愬彇鍔熻兘銆?
package cfgscan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/memstore"
)

// DrupalExtractor 妫€娴?Drupal routing.yml 涓殑璺敱瀹氫箟銆?
type DrupalExtractor struct{}

var _ contracts3.Extractor = (*DrupalExtractor)(nil)

// 璺敱鍚嶇О + path 琛屽尮閰嶃€?
var drupalRouteRe = regexp.MustCompile(`(?m)^(\w+):\s*\n\s+path:\s*['"]([^'"]+)['"]`)

// HTTP methods 琛屽尮閰嶃€?
var drupalMethodsRe = regexp.MustCompile(`methods:\s*\[([^\]]+)\]`)

// Controller 琛屽尮閰嶃€?
var drupalControllerRe = regexp.MustCompile(`_controller:\s*['"]([^'"]+)['"]`)

// SupportedLanguages 杩斿洖鏀寔鐨勮瑷€鍒楄〃銆?
func (e *DrupalExtractor) SupportedLanguages() []string {
	return []string{"php"}
}

// Extract 鎵弿 Drupal routing.yml 涓殑璺敱瀹氫箟骞惰繑鍥炲绾︺€?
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
			meta["path_params"] = paramNames
		}
		out = append(out, contracts3.Contract{
			ID:        contractID,
			Type:      contracts3.ContractHTTP,
			Role:      contracts3.RoleProvider,
			FilePath:  filePath,
			Meta:      meta,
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