// Package codescan provides Rails Controller-Action route binding contract extraction.
// Laravel routes are handled by the parser PHP RouteProcessor.
package codescan

import (
	"context"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

type HandlerBindExtractor struct{}

var (
	railsToRe        = regexp.MustCompile(`to:\s*['"](\w+)#(\w+)['"]`)
	railsResourcesRe = regexp.MustCompile(`resources\s*:(\w+)`)
	railsMethodRe    = regexp.MustCompile(`(get|post|put|delete|patch)\s*['"]([^'"]+)['"]`)
	railsViaRe       = regexp.MustCompile(`via:\s*:(\w+)`)
	railsParamRe     = regexp.MustCompile(`:(\w+)`)
)
var railsResourceRoutes = []struct {
	action, method, suffix string
}{
	{"index", "GET", ""},
	{"create", "GET", "/new"},
	{"show", "GET", "/:id"},
	{"edit", "GET", "/:id/edit"},
	{"update", "PUT", "/:id"},
	{"destroy", "DELETE", "/:id"},
}

func (e *HandlerBindExtractor) SupportedLanguages() []string {
	return []string{basetypes.LanguageRuby}
}
// Extract records Rails route facts without resolving cross-file action symbols.
func (e *HandlerBindExtractor) Extract(_ context.Context, filePath string, src []byte, _ memstore.ContextStore) []contractmodel.Contract {
	if !strings.HasSuffix(filePath, ".rb") {
		return nil
	}
	// Extraction records route facts; only the scoped resolver confirms a handler.
	return e.extractRails(filePath, src)
}
func (e *HandlerBindExtractor) extractRails(filePath string, src []byte) []contractmodel.Contract {
	lines := strings.Split(string(src), "\n")
	var out []contractmodel.Contract
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if m := railsResourcesRe.FindStringSubmatch(trimmed); m != nil {
			resourceName := m[1]
			for _, rr := range railsResourceRoutes {
				rawPath := "/" + resourceName + rr.suffix
				contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(rr.method, rawPath)
				meta := map[string]any{
					basetypes.MetaPath:       canonicalPath,
					basetypes.MetaMethod:     rr.method,
					basetypes.MetaController: resourceName,
					basetypes.MetaAction:     rr.action,
					basetypes.MetaFramework:  basetypes.FrameworkRails,
					basetypes.MetaLanguage:   basetypes.LanguageRuby,
				}
				if len(paramNames) > 0 {
					meta[basetypes.MetaPathParams] = paramNames
				}
				out = append(out, contractmodel.Contract{
					ID: contractID, Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
					FilePath: filePath, Line: i + 1, Meta: meta, Origin: basetypes.OriginTextMatched,
				})
			}
			continue
		}
		if strings.HasPrefix(trimmed, "match") {
			toM := railsToRe.FindStringSubmatch(trimmed)
			if toM == nil {
				continue
			}
			path := extractMatchPath(trimmed)
			if path == "" {
				continue
			}
			method := "ANY"
			if viaM := railsViaRe.FindStringSubmatch(trimmed); viaM != nil {
				method = strings.ToUpper(viaM[1])
			}
			contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, path)
			meta := map[string]any{
				basetypes.MetaPath:       canonicalPath,
				basetypes.MetaMethod:     method,
				basetypes.MetaController: toM[1],
				basetypes.MetaAction:     toM[2],
				basetypes.MetaFramework:  basetypes.FrameworkRails,
				basetypes.MetaLanguage:   basetypes.LanguageRuby,
			}
			if len(paramNames) > 0 {
				meta[basetypes.MetaPathParams] = paramNames
			}
			out = append(out, contractmodel.Contract{
				ID: contractID, Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
				FilePath: filePath, Line: i + 1, Meta: meta, Origin: basetypes.OriginTextMatched,
			})
			continue
		}
		methodM := railsMethodRe.FindStringSubmatch(trimmed)
		if methodM == nil {
			continue
		}
		toM := railsToRe.FindStringSubmatch(trimmed)
		if toM == nil {
			continue
		}
		method := strings.ToUpper(methodM[1])
		contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, methodM[2])
		meta := map[string]any{
			basetypes.MetaPath:       canonicalPath,
			basetypes.MetaMethod:     method,
			basetypes.MetaController: toM[1],
			basetypes.MetaAction:     toM[2],
			basetypes.MetaFramework:  basetypes.FrameworkRails,
			basetypes.MetaLanguage:   basetypes.LanguageRuby,
		}
		if len(paramNames) > 0 {
			meta[basetypes.MetaPathParams] = paramNames
		}
		out = append(out, contractmodel.Contract{
			ID: contractID, Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
			FilePath: filePath, Line: i + 1, Meta: meta, Origin: basetypes.OriginTextMatched,
		})
	}
	return out
}
func extractMatchPath(trimmed string) string {
	start := strings.Index(trimmed, "match")
	if start < 0 {
		return ""
	}
	rest := trimmed[start+5:]
	rest = strings.TrimSpace(rest)
	if len(rest) < 3 {
		return ""
	}
	quote := rest[0]
	if quote != '\'' && quote != '"' {
		return ""
	}
	end := strings.IndexByte(rest[1:], quote)
	if end < 0 {
		return ""
	}
	return rest[1 : end+1]
}
func findClosestAction(actions []struct {
	controller, action string
	lineNum            int
}, line int) int {
	best, bestDist := -1, 999999
	for i, a := range actions {
		dist := line - a.lineNum
		if dist >= 0 && dist < bestDist {
			best, bestDist = i, dist
		}
	}
	return best
}
