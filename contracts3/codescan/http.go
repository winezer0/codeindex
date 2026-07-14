// Package http 鎻愪緵 HTTP REST 鍗忚濂戠害鎻愬彇鍔熻兘銆?
package codescan

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// HTTPExtractor 妫€娴嬭法璇█鐨?HTTP 璺敱鎻愪緵鏂瑰拰娑堣垂鏂规ā寮忋€?
type HTTPExtractor struct {
	// ClientAliases 鏄」鐩畾涔夌殑鍖呰 HTTP 瀹㈡埛绔嚱鏁板悕銆?
	ClientAliases []string
}

var _ contracts3.Extractor = (*HTTPExtractor)(nil)

// SupportedLanguages 杩斿洖鏀寔鐨勮瑷€鍒楄〃銆?
func (h *HTTPExtractor) SupportedLanguages() []string {
	return []string{
		"go", "typescript", "javascript", "python",
		"java", "kotlin", "dart", "swift",
		"rust", "csharp", "ruby", "php", "elixir",
	}
}

// Extract 鎵弿婧愮爜涓殑 HTTP 璺敱妯″紡骞惰繑鍥炲绾︺€?
func (h *HTTPExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	lang := detectLanguage(filePath)
	if markers, ok := prefilterMarkers[lang]; ok && !hasAny(src, markers) {
		if !mentionsAnyAlias(src, h.ClientAliases) {
			return nil
		}
	}

	text := string(src)
	lines := strings.Split(text, "\n")

	fileNodes := store.GetFileNodes(filePath)
	sort.Slice(fileNodes, func(i, j int) bool {
		return fileNodes[i].StartLine < fileNodes[j].StartLine
	})

	var out []contracts3.Contract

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
			contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID(method, path)
			symbolID := contracts3.FindEnclosingSymbol(fileNodes, contracts3.LineAtOffset(lines, m[0]))

			meta := map[string]any{
				"method":    method,
				"path":      canonicalPath,
				"framework": pat.framework,
				"language":  lang,
			}
			if len(paramNames) > 0 {
				meta["path_params"] = paramNames
			}
			out = append(out, contracts3.Contract{
				ID:         contractID,
				Type:       contracts3.ContractHTTP,
				Role:       pat.role,
				SymbolID:   symbolID,
				FilePath:   filePath,
				Line:       contracts3.LineAtOffset(lines, m[0]),
				Meta:       meta,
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

// --- 鍐呴儴绫诲瀷 ---

type httpPattern struct {
	re         *regexp.Regexp
	role       contracts3.Role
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
		role:       contracts3.RoleProvider,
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
		role:       contracts3.RoleProvider,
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
		role:       contracts3.RoleProvider,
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
		role:       contracts3.RoleProvider,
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
		role:       contracts3.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "nestjs",
		confidence: 0.9,
		languages:  []string{"typescript", "javascript"},
	},
	// Python fastapi/flask
	{
		re:         regexp.MustCompile(`@\w+\.(get|post|put|delete|patch|head|options)\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts3.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "fastapi/flask",
		confidence: 0.9,
		languages:  []string{"python"},
	},
	// Python flask route
	{
		re:         regexp.MustCompile(`@\w+\.route\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts3.RoleProvider,
		method:     "ANY",
		pathGrp:    1,
		framework:  "flask",
		confidence: 0.9,
		languages:  []string{"python"},
	},
	// Java Spring
	{
		re:         regexp.MustCompile(`@(Get|Post|Put|Delete|Patch)Mapping\s*\(\s*(?:value\s*=\s*)?['"]([^"']+)['"]`),
		role:       contracts3.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "spring",
		confidence: 0.9,
		languages:  []string{"java", "kotlin"},
	},
	// Java JAX-RS
	{
		re:         regexp.MustCompile(`@(GET|POST|PUT|DELETE|PATCH)\s+@Path\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts3.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "jaxrs",
		confidence: 0.9,
		languages:  []string{"java", "kotlin"},
	},
	// Go consumers
	{
		re:         regexp.MustCompile(`http\.(Get|Post|Head)\s*\(\s*"([^"]+)"`),
		role:       contracts3.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "net/http",
		confidence: 0.9,
		languages:  []string{"go"},
	},
	// TS/JS axios
	{
		re:         regexp.MustCompile(`axios\.(get|post|put|delete|patch)\s*\(\s*['"]([^'"]+)['"]`),
		role:       contracts3.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "axios",
		confidence: 0.85,
		languages:  []string{"typescript", "javascript"},
	},
	// Python requests
	{
		re:         regexp.MustCompile(`requests\.(get|post|put|delete|patch)\s*\(\s*['"]([^"']+)['"]`),
		role:       contracts3.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "requests",
		confidence: 0.85,
		languages:  []string{"python"},
	},
	// Rust reqwest
	{
		re:         regexp.MustCompile(`reqwest::(get|post|put|delete)\s*\(\s*"([^"]+)"`),
		role:       contracts3.RoleConsumer,
		methodGrp:  1,
		pathGrp:    2,
		framework:  "reqwest",
		confidence:  0.85,
		languages:  []string{"rust"},
	},
}

// --- 杈呭姪鍑芥暟 ---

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

func findFunctionNode(nodes []*basetypes.Node, name string) *basetypes.Node {
	for _, n := range nodes {
		if n != nil && (n.Name == name || n.QualName == name) {
			return n
		}
	}
	return nil
}

func (h *HTTPExtractor) detectClientAliasConsumers(filePath string, src []byte, lines []string, fileNodes []*basetypes.Node) []contracts3.Contract {
	var out []contracts3.Contract
	text := string(src)
	for _, alias := range h.ClientAliases {
		re := regexp.MustCompile(regexp.QuoteMeta(alias) + `\(\s*['"]` + "`" + `([^'"]+)['"]` + "`" + `\)`)
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			path := text[m[2]:m[3]]
			contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID("CALL", path)
			lineNum := contracts3.LineAtOffset(lines, m[0])
			symbolID := contracts3.FindEnclosingSymbol(fileNodes, lineNum)

			meta := map[string]any{"path": canonicalPath, "alias": alias}
			if len(paramNames) > 0 {
				meta["path_params"] = paramNames
			}
			out = append(out, contracts3.Contract{
				ID:         contractID,
				Type:       contracts3.ContractHTTP,
				Role:       contracts3.RoleConsumer,
				SymbolID:   symbolID,
				FilePath:   filePath,
				Line:       lineNum,
				Meta:       meta,
				Confidence: 0.85,
			})
		}
	}
	return out
}

// Ensure sort is used
var _ = sort.Slice

func init() {
	contracts3.RegisterExtractor(&HTTPExtractor{})
}