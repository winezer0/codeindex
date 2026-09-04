// Package cfgscan provides Play Framework routes file contract extraction.
package cfgscan

import (
	"context"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// PlayExtractor detects route definitions in Play Framework conf/routes files.
type PlayExtractor struct{}

// Route line matching: METHOD /path handler.
var playRouteRe = regexp.MustCompile(`(?m)^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(/\S+)\s+(\S+)`)

// SupportedLanguages returns the list of supported languages.
func (e *PlayExtractor) SupportedLanguages() []string {
	return []string{"scala"}
}

// Extract scans route definitions in Play routes files and returns contracts.
func (e *PlayExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	if !strings.Contains(filePath, "routes") {
		return nil
	}
	var out []contractmodel.Contract
	text := string(src)
	lines := strings.Split(text, "\n")
	for _, m := range playRouteRe.FindAllStringSubmatchIndex(text, -1) {
		method := text[m[2]:m[3]]
		path := text[m[4]:m[5]]
		ctrl := text[m[6]:m[7]]
		contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, path)
		meta := map[string]any{
			basetypes.MetaPath:       canonicalPath,
			basetypes.MetaMethod:     method,
			basetypes.MetaController: ctrl,
			basetypes.MetaFramework:  basetypes.FrameworkPlay,
			basetypes.MetaLanguage:   basetypes.LanguageScala,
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
