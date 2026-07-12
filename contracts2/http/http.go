// Package http 提供 HTTP REST 协议契约提取功能。
package http

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

// HTTPExtractor 检测跨语言的 HTTP 路由提供方和消费方模式。
type HTTPExtractor struct {
	// ClientAliases 是项目定义的包装 HTTP 客户端函数名。
	ClientAliases []string
}

var _ contracts2.Extractor = (*HTTPExtractor)(nil)
var _ contracts2.TreeAwareExtractor = (*HTTPExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (h *HTTPExtractor) SupportedLanguages() []string {
	return []string{
		"go", "typescript", "javascript", "python",
		"java", "kotlin", "dart", "swift",
		"rust", "csharp", "ruby", "php", "elixir",
	}
}

// Extract 扫描源码中的 HTTP 路由模式并返回契约。
func (h *HTTPExtractor) Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []contracts2.Contract {
	lang := detectLanguage(filePath)
	if markers, ok := prefilterMarkers[lang]; ok && !hasAny(src, markers) {
		if !mentionsAnyAlias(src, h.ClientAliases) {
			return nil
		}
	}

	text := string(src)
	lines := strings.Split(text, "\n")

	fileNodes := filterFileNodes(filePath, nodes)
	sort.Slice(fileNodes, func(i, j int) bool {
		return fileNodes[i].StartLine < fileNodes[j].StartLine
	})

	var out []contracts2.Contract

	for _, pat := range httpPatterns {
		if !patternMatchesLang(pat, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			method := pat.method
			if pat.methodGrp > 0 {
				method = strings.ToUpper(text[m[pat.methodGrp*2]:m[pat.methodGrp*2+1]])
			}
			path := text[m[pat.pathGrp*2]:m[pat.pathGrp*2+1]]
			normPath := contracts2.NormalizeHTTPPath(path)
			symbolID := findEnclosingSymbol(fileNodes, lineAtOffset(lines, m[0]))

			contractID := contracts2.MakeContractID(contracts2.ContractHTTP, method+" "+normPath, method, "", normPath)
			out = append(out, contracts2.Contract{
				ID:         contractID,
				Type:       contracts2.ContractHTTP,
				Role:       pat.role,
				SymbolID:   symbolID,
				FilePath:   filePath,
				Line:       lineAtOffset(lines, m[0]),
				Meta: map[string]any{
					"method":    method,
					"path":      normPath,
					"framework": pat.framework,
					"language":  lang,
				},
				Confidence: pat.confidence,
			})

			if pat.handlerGrp > 0 && m[pat.handlerGrp*2] >= 0 {
				handler := text[m[pat.handlerGrp*2]:m[pat.handlerGrp*2+1]]
				if handlerNode := findFunctionNode(fileNodes, handler); handlerNode != nil {
					out[len(out)-1].SymbolID = handlerNode.ID
				}
			}
		}
	}

	if len(h.ClientAliases) > 0 {
		out = append(out, h.detectClientAliasConsumers(filePath, src, lines, fileNodes)...)
	}

	return out
}

// ExtractWithTree 是树感知变体。
func (h *HTTPExtractor) ExtractWithTree(
	filePath string,
	src []byte,
	nodes []*basetypes.Node,
	edges []*basetypes.Edge,
	tree basetypes.ParseTreeHandle,
) []contracts2.Contract {
	return h.Extract(filePath, src, nodes, edges)
}

// --- 内部类型 ---

type httpPattern struct {
	re         *regexp.Regexp
	role       contracts2.Role
	method     string
	methodGrp  int
	pathGrp    int
	handlerGrp int
	framework  string
	confidence float64
	languages  []string
}

func patternMatchesLang(pat httpPattern, lang string) bool {
	if len(pat.languages) == 0 {
		return true
	}
	for _, l := range pat.languages {
		if l == lang {
			return true
		}
	}
	return false
}

var httpPatterns = []httpPattern{
	// Go 1.22+ stdlib mux
	{
		re:         regexp.MustCompile(`(?:Handle|HandleFunc)\s*\(\s*"(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+([^"]+)"\s*(?:,\s*(\w+))?`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		handlerGrp: 3,
		framework:  "net/http",
		confidence: 0.95,
		languages:  []string{"go"},
	},
	// Go router method calls (gin/echo/chi)
	{
		re:         regexp.MustCompile(`(?:r|g|e|router|group|api|v1|mux|app)\.(Get|Post|Put|Delete|Patch|Head|Options)\s*\(\s*"([^"]+)"\s*(?:,\s*(\w+))?`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		handlerGrp: 3,
		framework:  "gin/echo/chi",
		confidence: 0.9,
		languages:  []string{"go"},
	},
	// Go fiber
	{
		re:         regexp.MustCompile(`\.(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s*\(\s*"(/[^"]+)"\s*(?:,\s*(\w+))?`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		handlerGrp: 3,
		framework:  "fiber",
		confidence: 0.9,
		languages:  []string{"go"},
	},
	// TS/JS express
	{
		re:         regexp.MustCompile(`(?:app|router)\.(get|post|put|delete|patch|head|options|all)\s*\(\s*['"]([^'"]+)['"]\s*(?:,\s*(\w+))?`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		handlerGrp: 3,
		framework:  "express",
		confidence: 0.9,
		languages:  []string{"typescript", "javascript"},
	},
	// NestJS
	{
		re:         regexp.MustCompile(`@(Get|Post|Put|Delete|Patch|Head|Options)\s*\(\s*['"]([^'"]+)['"` + "`" + `]`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "nestjs",
		confidence: 0.9,
		languages:  []string{"typescript", "javascript"},
	},
	// Python fastapi/flask
	{
		re:         regexp.MustCompile(`@\w+\.(get|post|put|delete|patch|head|options)\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "fastapi/flask",
		confidence: 0.9,
		languages:  []string{"python"},
	},
	// Python flask route
	{
		re:         regexp.MustCompile(`@\w+\.route\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts2.RoleProvider,
		method:     "ANY",
		pathGrp:    1,
		framework:  "flask",
		confidence: 0.9,
		languages:  []string{"python"},
	},
	// Java Spring
	{
		re:         regexp.MustCompile(`@(Get|Post|Put|Delete|Patch)Mapping\s*\(\s*(?:value\s*=\s*)?['"]([^"']+)['"]`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "spring",
		confidence: 0.9,
		languages:  []string{"java", "kotlin"},
	},
	// Java JAX-RS
	{
		re:         regexp.MustCompile(`@(GET|POST|PUT|DELETE|PATCH)\s+@Path\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts2.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "jaxrs",
		confidence: 0.9,
		languages:  []string{"java", "kotlin"},
	},
	// Go consumers
	{
		re:         regexp.MustCompile(`http\.(Get|Post|Head)\s*\(\s*"([^"]+)"`),
		role:       contracts2.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "net/http",
		confidence: 0.9,
		languages:  []string{"go"},
	},
	// TS/JS axios
	{
		re:         regexp.MustCompile(`axios\.(get|post|put|delete|patch)\s*\(\s*['"]([^'"]+)['"]`),
		role:       contracts2.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "axios",
		confidence: 0.85,
		languages:  []string{"typescript", "javascript"},
	},
	// Python requests
	{
		re:         regexp.MustCompile(`requests\.(get|post|put|delete|patch)\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts2.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "requests",
		confidence: 0.85,
		languages:  []string{"python"},
	},
	// Rust reqwest
	{
		re:         regexp.MustCompile(`reqwest::(get|post|put|delete)\s*\(\s*"([^"]+)"`),
		role:       contracts2.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "reqwest",
		confidence:  0.85,
		languages:  []string{"rust"},
	},
}

// --- 辅助函数 ---

func detectLanguage(filePath string) string {
	switch filepath.Ext(filePath) {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".py":
		return "python"
	case ".java":
		return "java"
	case ".kt", ".kts":
		return "kotlin"
	case ".dart":
		return "dart"
	case ".rs":
		return "rust"
	case ".swift":
		return "swift"
	case ".cs":
		return "csharp"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".ex", ".exs":
		return "elixir"
	}
	return ""
}

var prefilterMarkers = map[string][][]byte{
	"go":         {[]byte("http."), []byte(".Get("), []byte(".Post("), []byte("HandleFunc"), []byte("Handle("), []byte("r.GET"), []byte("r.POST")},
	"typescript": {[]byte("fetch("), []byte("axios"), []byte("@Get("), []byte("app."), []byte("router.")},
	"javascript": {[]byte("fetch("), []byte("axios"), []byte("@Get("), []byte("app."), []byte("router.")},
	"python":     {[]byte(".get("), []byte(".post("), []byte("@app."), []byte("@router.")},
	"java":       {[]byte("Mapping"), []byte("@Path"), []byte("HttpClient")},
	"kotlin":     {[]byte("Mapping"), []byte("@Path"), []byte("HttpClient")},
	"dart":       {[]byte("HttpClient"), []byte("package:http")},
	"rust":       {[]byte("reqwest"), []byte(".get("), []byte(".post(")},
	"csharp":     {[]byte("HttpClient"), []byte("[HttpGet")},
	"ruby":       {[]byte("get "), []byte("post "), []byte("Net::HTTP")},
	"php":        {[]byte("$_GET"), []byte("$_POST"), []byte("curl_")},
	"elixir":     {[]byte("HTTPoison"), []byte("Tesla.")},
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

func mentionsAnyAlias(src []byte, aliases []string) bool {
	if len(aliases) == 0 {
		return false
	}
	text := string(src)
	for _, alias := range aliases {
		if strings.Contains(text, alias) {
			return true
		}
	}
	return false
}

func filterFileNodes(filePath string, nodes []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range nodes {
		if n != nil && n.FilePath == filePath {
			result = append(result, n)
		}
	}
	return result
}

func findEnclosingSymbol(nodes []*basetypes.Node, line int) string {
	var best *basetypes.Node
	for _, n := range nodes {
		if n != nil && n.StartLine <= line && n.EndLine >= line {
			if best == nil || (n.EndLine-n.StartLine) < (best.EndLine-best.StartLine) {
				best = n
			}
		}
	}
	if best == nil {
		return ""
	}
	if best.QualName != "" {
		return best.QualName
	}
	return best.ID
}

func findFunctionNode(nodes []*basetypes.Node, name string) *basetypes.Node {
	for _, n := range nodes {
		if n != nil && (n.Name == name || n.QualName == name) {
			return n
		}
	}
	return nil
}

func lineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, l := range lines {
		pos += len(l) + 1
		if pos > offset {
			return i + 1
		}
	}
	return len(lines)
}

func (h *HTTPExtractor) detectClientAliasConsumers(filePath string, src []byte, lines []string, fileNodes []*basetypes.Node) []contracts2.Contract {
	var out []contracts2.Contract
	text := string(src)
	for _, alias := range h.ClientAliases {
		re := regexp.MustCompile(regexp.QuoteMeta(alias) + `\(\s*['"]` + "`" + `([^'"]+)['"]` + "`" + `\)`)
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			path := text[m[2]:m[3]]
			normPath := contracts2.NormalizeHTTPPath(path)
			lineNum := lineAtOffset(lines, m[0])
			symbolID := findEnclosingSymbol(fileNodes, lineNum)

			out = append(out, contracts2.Contract{
				ID:        contracts2.MakeContractID(contracts2.ContractHTTP, "CALL "+normPath, "CALL", "", normPath),
				Type:      contracts2.ContractHTTP,
				Role:      contracts2.RoleConsumer,
				SymbolID:  symbolID,
				FilePath:  filePath,
				Line:      lineNum,
				Meta:      map[string]any{"path": normPath, "alias": alias},
				Confidence: 0.85,
			})
		}
	}
	return out
}

// Ensure sort is used
var _ = sort.Slice
