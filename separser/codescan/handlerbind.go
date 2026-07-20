// Package handlerbind 提供 Rails Controller-Action 路由绑定契约提取功能。
// Laravel 路由由 parser PHP RouteProcessor 处理。
package codescan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

type HandlerBindExtractor struct{}

var _ model.Extractor = (*HandlerBindExtractor)(nil)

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
	return []string{"ruby"}
}

func (e *HandlerBindExtractor) Extract(filePath string, src []byte, store memstore.Store) []model.Contract {
	if !strings.HasSuffix(filePath, ".rb") {
		return nil
	}
	return e.extractRails(filePath, src)
}

func (e *HandlerBindExtractor) extractRails(filePath string, src []byte) []model.Contract {
	lines := strings.Split(string(src), "\n")
	var out []model.Contract

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if m := railsResourcesRe.FindStringSubmatch(trimmed); m != nil {
			resourceName := m[1]
			for _, rr := range railsResourceRoutes {
				rawPath := "/" + resourceName + rr.suffix
				contractID, canonicalPath, paramNames := model.MakeHTTPContractID(rr.method, rawPath)
				meta := map[string]any{
					basetypes.MetaPath:       canonicalPath,
					basetypes.MetaMethod:     rr.method,
					basetypes.MetaController: resourceName,
					basetypes.MetaAction:     rr.action,
					basetypes.MetaFramework:  "rails",
					basetypes.MetaLanguage:   "ruby",
				}
				if len(paramNames) > 0 {
					meta[basetypes.MetaPathParams] = paramNames
				}
				out = append(out, model.Contract{
					ID: contractID, Type: model.ContractHTTP, Role: model.RoleProvider,
					FilePath: filePath, Line: i + 1, Meta: meta, Confidence: 0.85,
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
			contractID, canonicalPath, paramNames := model.MakeHTTPContractID(method, path)
			meta := map[string]any{
				basetypes.MetaPath:       canonicalPath,
				basetypes.MetaMethod:     method,
				basetypes.MetaController: toM[1],
				basetypes.MetaAction:     toM[2],
				basetypes.MetaFramework:  "rails",
				basetypes.MetaLanguage:   "ruby",
			}
			if len(paramNames) > 0 {
				meta[basetypes.MetaPathParams] = paramNames
			}
			out = append(out, model.Contract{
				ID: contractID, Type: model.ContractHTTP, Role: model.RoleProvider,
				FilePath: filePath, Line: i + 1, Meta: meta, Confidence: 0.85,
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
		contractID, canonicalPath, paramNames := model.MakeHTTPContractID(method, methodM[2])
		meta := map[string]any{
			basetypes.MetaPath:       canonicalPath,
			basetypes.MetaMethod:     method,
			basetypes.MetaController: toM[1],
			basetypes.MetaAction:     toM[2],
			basetypes.MetaFramework:  "rails",
			basetypes.MetaLanguage:   "ruby",
		}
		if len(paramNames) > 0 {
			meta[basetypes.MetaPathParams] = paramNames
		}
		out = append(out, model.Contract{
			ID: contractID, Type: model.ContractHTTP, Role: model.RoleProvider,
			FilePath: filePath, Line: i + 1, Meta: meta, Confidence: 0.85,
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
