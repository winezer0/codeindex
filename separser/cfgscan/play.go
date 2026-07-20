// Package play 提供 Play Framework routes 文件路由契约提取功能。
package cfgscan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// PlayExtractor 检测 Play Framework conf/routes 文件中的路由定义。
type PlayExtractor struct{}

var _ model.Extractor = (*PlayExtractor)(nil)

// 路由行匹配：METHOD /path handler。
var playRouteRe = regexp.MustCompile(`(?m)^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(/\S+)\s+(\S+)`)

// SupportedLanguages 返回支持的语言列表。
func (e *PlayExtractor) SupportedLanguages() []string {
	return []string{"scala"}
}

// Extract 扫描 Play routes 文件中的路由定义并返回契约。
func (e *PlayExtractor) Extract(filePath string, src []byte, store memstore.Store) []model.Contract {
	if !strings.Contains(filePath, "routes") {
		return nil
	}

	var out []model.Contract
	text := string(src)

	for _, m := range playRouteRe.FindAllStringSubmatchIndex(text, -1) {
		method := text[m[2]:m[3]]
		path := text[m[4]:m[5]]
		ctrl := text[m[6]:m[7]]
		contractID, canonicalPath, paramNames := model.MakeHTTPContractID(method, path)

		meta := map[string]any{
			basetypes.MetaPath:       canonicalPath,
			basetypes.MetaMethod:     method,
			basetypes.MetaController: ctrl,
			basetypes.MetaFramework:  "play",
			basetypes.MetaLanguage:   "scala",
		}
		if len(paramNames) > 0 {
			meta[basetypes.MetaPathParams] = paramNames
		}
		out = append(out, model.Contract{
			ID:         contractID,
			Type:       model.ContractHTTP,
			Role:       model.RoleProvider,
			FilePath:   filePath,
			Meta:       meta,
			Confidence: 0.95,
		})
	}

	return out
}
