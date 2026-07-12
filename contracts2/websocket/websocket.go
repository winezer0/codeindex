// Package websocket 提供 WebSocket 长连接契约提取功能。
package websocket

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// WebSocketExtractor 检测 WebSocket 事件发送和监听模式。
type WebSocketExtractor struct{}

var _ contracts2.Extractor = (*WebSocketExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *WebSocketExtractor) SupportedLanguages() []string {
	return []string{"go", "typescript", "javascript", "python"}
}

// Extract 扫描源码中的 WebSocket 模式并返回契约。
func (e *WebSocketExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
	text := string(src)
	var out []contracts2.Contract

	for _, pat := range wsEmitPatterns {
		if len(pat.langs) > 0 && !containsStr(pat.langs, lang) { continue }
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
		if len(pat.langs) > 0 && !containsStr(pat.langs, lang) { continue }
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

func detectLanguage(filePath string) string {
	switch {
	case strings.HasSuffix(filePath, ".go"): return "go"
	case strings.HasSuffix(filePath, ".ts"), strings.HasSuffix(filePath, ".tsx"): return "typescript"
	case strings.HasSuffix(filePath, ".js"), strings.HasSuffix(filePath, ".jsx"): return "javascript"
	case strings.HasSuffix(filePath, ".py"): return "python"
	}
	return ""
}

func containsStr(ss []string, s string) bool {
	for _, v := range ss { if v == s { return true } }
	return false
}
