// Package play 鎻愪緵 Play Framework routes 鏂囦欢璺敱濂戠害鎻愬彇鍔熻兘銆?
package cfgscan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/memstore"
)

// PlayExtractor 妫€娴?Play Framework conf/routes 鏂囦欢涓殑璺敱瀹氫箟銆?
type PlayExtractor struct{}

var _ contracts3.Extractor = (*PlayExtractor)(nil)

// 璺敱琛屽尮閰嶏細METHOD /path handler銆?
var playRouteRe = regexp.MustCompile(`(?m)^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(/\S+)\s+(\S+)`)

// SupportedLanguages 杩斿洖鏀寔鐨勮瑷€鍒楄〃銆?
func (e *PlayExtractor) SupportedLanguages() []string {
	return []string{"scala"}
}

// Extract 鎵弿 Play routes 鏂囦欢涓殑璺敱瀹氫箟骞惰繑鍥炲绾︺€?
func (e *PlayExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	if !strings.Contains(filePath, "routes") {
		return nil
	}

	var out []contracts3.Contract
	text := string(src)

	for _, m := range playRouteRe.FindAllStringSubmatchIndex(text, -1) {
		method := text[m[2]:m[3]]
		path := text[m[4]:m[5]]
		ctrl := text[m[6]:m[7]]
		contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID(method, path)

		meta := map[string]any{
			"path":       canonicalPath,
			"method":     method,
			"controller": ctrl,
			"framework":  "play",
			"language":   "scala",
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


func init() {
	contracts3.RegisterExtractor(&PlayExtractor{})
}