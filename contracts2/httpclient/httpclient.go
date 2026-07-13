// Package httpclient 提供跨语言 HTTP 客户端调用检测功能。
package httpclient

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
)

// ClientExtractor 检测各语言标准库和主流 HTTP 客户端库的消费端调用。
type ClientExtractor struct{}

var _ contracts2.Extractor = (*ClientExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *ClientExtractor) SupportedLanguages() []string {
	return []string{"python", "ruby", "php", "java", "kotlin", "rust"}
}

// Extract 扫描源码中的 HTTP 客户端调用并返回消费端契约。
func (e *ClientExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
	lang := contracts2.DetectLanguage(filePath)
	if lang == "" {
		return nil
	}

	if markers, ok := prefilterMarkers[lang]; ok && !hasAny(src, markers) {
		return nil
	}

	text := string(src)
	lines := strings.Split(text, "\n")

	var out []contracts2.Contract

	for _, pat := range clientPatterns {
		if !contracts2.ContainsString(pat.langs, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			submatches := extractSubmatches(text, m)
			method, path := pat.extract(submatches)
			if path == "" {
				continue
			}
			normPath := contracts2.NormalizeHTTPPath(path)
			lineNum := contracts2.LineAtOffset(lines, m[0])
			symbolID := contracts2.FindEnclosingSymbol(store.GetFileNodes(filePath), lineNum)

			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
			out = append(out, contracts2.Contract{
				ID:         contractID,
				Type:       contracts2.ContractHTTP,
				Role:       contracts2.RoleConsumer,
				SymbolID:   symbolID,
				FilePath:   filePath,
				Line:       lineNum,
				Meta: map[string]any{
					"method":    method,
					"path":      normPath,
					"framework": pat.framework,
					"language":  lang,
				},
				Confidence: 0.85,
			})
		}
	}

	return out
}

// --- 内部类型 ---

// clientPattern 定义一种语言的 HTTP 客户端调用匹配模式。
type clientPattern struct {
	re        *regexp.Regexp
	framework string
	langs     []string
	extract   func(submatches []string) (method, path string)
}

// extractSubmatches 将 FindAllStringSubmatchIndex 的结果转为子匹配字符串切片。
func extractSubmatches(text string, indices []int) []string {
	n := len(indices) / 2
	result := make([]string, n)
	for i := range n {
		result[i] = text[indices[2*i]:indices[2*i+1]]
	}
	return result
}

// var clientPatterns 定义所有跨语言 HTTP 客户端调用正则模式。
var clientPatterns = []clientPattern{
	// Python requests / httpx
	{
		re:        regexp.MustCompile(`(?m)(requests|httpx)\.(get|post|put|delete|patch|head|options)\s*\(\s*["']([^"']+)["']`),
		framework: "requests",
		langs:     []string{"python"},
		extract:   func(s []string) (string, string) { return strings.ToUpper(s[2]), s[3] },
	},
	// Python urllib
	{
		re:        regexp.MustCompile(`(?m)urllib\.request\.urlopen\s*\(\s*["']([^"']+)["']`),
		framework: "urllib",
		langs:     []string{"python"},
		extract:   func(s []string) (string, string) { return "GET", s[1] },
	},
	// Ruby Net::HTTP
	{
		re:        regexp.MustCompile(`(?m)Net::HTTP\.(get|post|put|delete|head)\s*\(\s*URI\s*\(\s*["']([^"']+)["']`),
		framework: "Net::HTTP",
		langs:     []string{"ruby"},
		extract:   func(s []string) (string, string) { return strings.ToUpper(s[1]), s[2] },
	},
	// Ruby HTTParty / Faraday / RestClient
	{
		re:        regexp.MustCompile(`(?m)(HTTParty|Faraday|RestClient)\.(get|post|put|delete)\s*\(\s*["']([^"']+)["']`),
		framework: "HTTParty/Faraday/RestClient",
		langs:     []string{"ruby"},
		extract:   func(s []string) (string, string) { return strings.ToUpper(s[2]), s[3] },
	},
	// PHP Guzzle
	{
		re:        regexp.MustCompile(`(?m)\$guzzle->(get|post|put|delete|patch)\s*\(\s*["']([^"']+)["']`),
		framework: "guzzle",
		langs:     []string{"php"},
		extract:   func(s []string) (string, string) { return strings.ToUpper(s[1]), s[2] },
	},
	// PHP file_get_contents
	{
		re:        regexp.MustCompile(`(?m)file_get_contents\s*\(\s*["']([^"']+)["']`),
		framework: "file_get_contents",
		langs:     []string{"php"},
		extract:   func(s []string) (string, string) { return "GET", s[1] },
	},
	// Java / Kotlin RestTemplate
	{
		re:        regexp.MustCompile(`(?m)(?:RestTemplate|restTemplate)\.(getForObject|get|post|put|delete|patch|head|options|exchange)\s*\(\s*["']([^"']+)["']`),
		framework: "RestTemplate",
		langs:     []string{"java", "kotlin"},
		extract: func(s []string) (string, string) {
			return mapRestTemplateMethod(s[1]), s[2]
		},
	},
	// Java / Kotlin method chain with .uri()
	{
		re:        regexp.MustCompile(`(?m)\.(get|post|put|delete|patch)\s*\(\s*\)\.uri\s*\(\s*["']([^"']+)["']`),
		framework: "WebClient",
		langs:     []string{"java", "kotlin"},
		extract:   func(s []string) (string, string) { return strings.ToUpper(s[1]), s[2] },
	},
	// Rust reqwest
	{
		re:        regexp.MustCompile(`(?m)reqwest::(?:Client::new\(\)\.)?(get|post|put|delete|patch)\s*\(\s*"([^"]+)"`),
		framework: "reqwest",
		langs:     []string{"rust"},
		extract:   func(s []string) (string, string) { return strings.ToUpper(s[1]), s[2] },
	},
}

// mapRestTemplateMethod 将 RestTemplate 方法名映射为标准 HTTP 方法。
func mapRestTemplateMethod(name string) string {
	switch strings.ToLower(name) {
	case "getforobject", "get":
		return "GET"
	case "postforobject", "post":
		return "POST"
	case "put":
		return "PUT"
	case "delete":
		return "DELETE"
	case "patchforobject", "patch":
		return "PATCH"
	case "headforheaders", "head":
		return "HEAD"
	case "optionsforallow", "options":
		return "OPTIONS"
	default:
		return strings.ToUpper(name)
	}
}

// --- 辅助函数 ---

var prefilterMarkers = map[string][][]byte{
	"python": {[]byte("requests."), []byte("httpx."), []byte("urllib.")},
	"ruby":   {[]byte("Net::HTTP"), []byte("HTTParty"), []byte("Faraday"), []byte("RestClient")},
	"php":    {[]byte("$guzzle"), []byte("file_get_contents")},
	"java":   {[]byte("RestTemplate"), []byte("WebClient"), []byte("HttpClient"), []byte("OkHttp")},
	"kotlin": {[]byte("RestTemplate"), []byte("WebClient"), []byte("HttpClient"), []byte("OkHttp")},
	"rust":   {[]byte("reqwest")},
}

func hasAny(src []byte, markers [][]byte) bool {
	text := string(src)
	for _, m := range markers {
		if strings.Contains(text, string(m)) {
			return true
		}
	}
	return false
}




func init() {
	contracts2.RegisterExtractor(&ClientExtractor{})
}
