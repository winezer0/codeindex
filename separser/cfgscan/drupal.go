// Package cfgscan provides Drupal framework routing.yml route contract extraction.
package cfgscan

import (
	"context"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// DrupalExtractor detects route definitions in Drupal routing.yml.
type DrupalExtractor struct{}

// Route name + path line matching.
var drupalRouteRe = regexp.MustCompile(`(?m)^(\w+):\s*\n\s+path:\s*['"]([^'"]+)['"]`)

// HTTP methods line matching.
var drupalMethodsRe = regexp.MustCompile(`methods:\s*\[([^\]]+)\]`)

// Controller line matching.
var drupalControllerRe = regexp.MustCompile(`_controller:\s*['"]([^'"]+)['"]`)

// SupportedLanguages returns the list of supported languages.
func (e *DrupalExtractor) SupportedLanguages() []string {
	return []string{basetypes.LanguagePHP}
}

// Extract scans route definitions in Drupal routing.yml and returns contracts.
func (e *DrupalExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	if !strings.Contains(filePath, ".routing.yml") {
		return nil
	}
	var out []contractmodel.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	for _, m := range drupalRouteRe.FindAllStringSubmatchIndex(text, -1) {
		routeName := text[m[2]:m[3]]
		path := text[m[4]:m[5]]
		method := findMethod(text, m[0])
		ctrl := findController(text, m[0])
		contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, path)
		meta := map[string]any{
			basetypes.MetaPath:       canonicalPath,
			basetypes.MetaMethod:     method,
			basetypes.MetaController: ctrl,
			basetypes.MetaFramework:  basetypes.FrameworkDrupal,
			basetypes.MetaLanguage:   basetypes.LanguagePHP,
			basetypes.MetaRouteName:  routeName,
		}
		if len(paramNames) > 0 {
			meta[basetypes.MetaPathParams] = paramNames
		}
		out = append(out, contractmodel.Contract{
			ID:       contractID,
			Type:     contractmodel.ContractHTTP,
			Role:     contractmodel.RoleProvider,
			FilePath: filePath,
			Line:     contractmodel.LineAtOffset(lines, m[0]),
			Meta:     meta,
			Origin:   basetypes.OriginTextMatched,
		})
	}
	return out
}

// findController extracts the controller from the subsequent text of a route definition.
func findController(text string, routeStart int) string {
	segment := text[routeStart:]
	if m := drupalControllerRe.FindStringSubmatchIndex(segment); m != nil {
		return segment[m[2]:m[3]]
	}
	return ""
}

// findMethod extracts the HTTP method from the subsequent text of a route definition.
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
