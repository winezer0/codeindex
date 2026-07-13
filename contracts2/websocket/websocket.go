// Package websocket 提供 WebSocket 长连接契约提取功能。
package websocket

import (
	"regexp"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// WebSocketExtractor 检测 WebSocket 事件发送和监听模式。
type WebSocketExtractor struct{}

var _ contracts2.Extractor = (*WebSocketExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *WebSocketExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python"}
}

// Extract 扫描源码中的 WebSocket 模式并返回契约。
func (e *WebSocketExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	lang := contracts2.DetectLanguage(filePath)
	text := string(src)
	var out []contracts2.Contract

	for _, pat := range wsEmitPatterns {
		if len(pat.langs) > 0 && !contracts2.ContainsString(pat.langs, lang) { continue }
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			event := text[m[2]:m[3]]
			contractID := contracts2.MakeContractID(contracts2.ContractWS, event, "", "", "")
			out = append(out, contracts2.Contract{
				ID: contractID, Type: contracts2.ContractWS, Role: contracts2.RoleProvider,
				FilePath: filePath, Meta: map[string]any{"event": event},
				Confidence: 0.85,
			})
		}
	}

	for _, pat := range wsListenPatterns {
		if len(pat.langs) > 0 && !contracts2.ContainsString(pat.langs, lang) { continue }
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			event := text[m[2]:m[3]]
			contractID := contracts2.MakeContractID(contracts2.ContractWS, event, "", "", "")
			out = append(out, contracts2.Contract{
				ID: contractID, Type: contracts2.ContractWS, Role: contracts2.RoleConsumer,
				FilePath: filePath, Meta: map[string]any{"event": event},
				Confidence: 0.8,
			})
		}
	}

	return out
}

type wsPattern struct {
	re    *regexp.Regexp
	langs []string
}

var wsEmitPatterns = []wsPattern{
	{re: regexp.MustCompile(`\.emit\(\s*"([^"]+)"`)},
	{re: regexp.MustCompile(`\.send\(\s*JSON\.stringify\(\s*\{\s*type:\s*"([^"]+)"`)},
}

var wsListenPatterns = []wsPattern{
	{re: regexp.MustCompile(`\.on\(\s*"([^"]+)"`)},
	{re: regexp.MustCompile(`\.addEventListener\(\s*"([^"]+)"`)},
}




func init() {
	contracts2.RegisterExtractor(&WebSocketExtractor{})
}
