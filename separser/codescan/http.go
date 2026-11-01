// Package codescan provides HTTP REST protocol contract extraction.
package codescan

import (
	"context"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// HTTPExtractor detects cross-language HTTP route provider and consumer patterns.
type HTTPExtractor struct {
	// ClientAliases are project-defined wrapper HTTP client function names.
	ClientAliases []string
}

// SupportedLanguages returns the list of supported languages.
func (h *HTTPExtractor) SupportedLanguages() []string {
	return []string{
		basetypes.LanguageGo, basetypes.LanguageTypeScript, basetypes.LanguageJavaScript, basetypes.LanguagePython,
		basetypes.LanguageJava, basetypes.LanguageKotlin, basetypes.LanguageDart, basetypes.LanguageSwift,
		basetypes.LanguageRust, basetypes.LanguageCSharp, basetypes.LanguageRuby, basetypes.LanguagePHP, basetypes.LanguageElixir,
	}
}

// Extract scans HTTP route patterns in source code and returns contracts.
func (h *HTTPExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	lang := detectLanguage(filePath)
	if markers, ok := prefilterMarkers[lang]; ok && !hasAny(src, markers) {
		if !mentionsAnyAlias(src, h.ClientAliases) {
			return nil
		}
	}
	text := string(src)
	lines := strings.Split(text, "\n")
	fileNodes, err := store.GetFileNodesContext(ctx, filePath)
	if err != nil {
		return nil
	}
	if len(fileNodes) == 0 {
		normalizedPath := filepath.ToSlash(filePath)
		if normalizedPath != filePath {
			fileNodes, err = store.GetFileNodesContext(ctx, normalizedPath)
			if err != nil {
				return nil
			}
		}
	}
	sort.Slice(fileNodes, func(i, j int) bool {
		return fileNodes[i].StartLine < fileNodes[j].StartLine
	})
	var out []contractmodel.Contract
	if lang == basetypes.LanguageGo {
		out = append(out, detectGoGorillaMuxRoutes(ctx, filePath, src, fileNodes, store)...)
	}
	for _, pat := range httpPatterns {
		if !patternMatchesLang(pat, lang) {
			continue
		}
		for _, m := range pat.re.FindAllStringSubmatchIndex(text, -1) {
			framework := pat.framework
			lineNum := contractmodel.LineAtOffset(lines, m[0])
			receiver := ""
			scope := ""
			if pat.frameworkFor != nil {
				receiver = matchGroupText(text, m, pat.receiverGrp)
				scope = goScopeForLine(text, fileNodes, lineNum)
				framework = pat.frameworkFor(text, receiver, scope)
				if framework == "" {
					continue
				}
			}
			method := pat.method
			if pat.methodGrp > 0 {
				method = strings.ToUpper(text[m[pat.methodGrp*2]:m[pat.methodGrp*2+1]])
			}
			path := text[m[pat.pathGrp*2]:m[pat.pathGrp*2+1]]
			handler := ""
			if pat.handlerGrp > 0 && m[pat.handlerGrp*2] >= 0 {
				handler = text[m[pat.handlerGrp*2]:m[pat.handlerGrp*2+1]]
			}
			if lang == basetypes.LanguageGo && framework == basetypes.FrameworkGin {
				path = goGinContractPath(path, receiver, scope)
				if hasParserGinRoute(ctx, store, filePath, lineNum, handler) {
					continue
				}
			}
			contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, path)
			host := ""
			external := false
			if pat.role == contractmodel.RoleConsumer {
				contractID, canonicalPath, host, external, paramNames = contractmodel.MakeHTTPConsumerContractID(method, path)
			}
			site := parserRouteSite{filePath: filePath, line: lineNum, framework: framework, method: method, path: canonicalPath}
			if (lang == basetypes.LanguageJavaScript || lang == basetypes.LanguageTypeScript) && framework == basetypes.FrameworkExpress {
				site.framework = ""
				site.column = m[0] - strings.LastIndex(text[:m[0]], "\n")
			}
			if pat.role == contractmodel.RoleProvider && hasParserRouteBinding(ctx, store, site) {
				continue
			}
			symbolID := contractmodel.FindEnclosingSymbol(fileNodes, lineNum)
			hasHandler := pat.handlerGrp > 0 && m[pat.handlerGrp*2] >= 0
			if hasHandler || pat.frameworkFor != nil {
				symbolID = ""
			}
			meta := map[string]any{
				basetypes.MetaMethod:    method,
				basetypes.MetaPath:      canonicalPath,
				basetypes.MetaFramework: framework,
				basetypes.MetaLanguage:  lang,
			}
			if host != "" {
				meta[basetypes.MetaHTTPHost] = host
			}
			if external {
				meta[basetypes.MetaHTTPExternal] = true
			}
			if pat.candidate {
				meta[basetypes.MetaRouterResolutionState] = basetypes.RouterResolutionCandidate
				meta[basetypes.MetaRouterFrameworkProof] = "import_receiver_scope"
			}
			if len(paramNames) > 0 {
				meta[basetypes.MetaPathParams] = paramNames
			}
			out = append(out, contractmodel.Contract{
				ID:       contractID,
				Type:     contractmodel.ContractHTTP,
				Role:     pat.role,
				SymbolID: symbolID,
				FilePath: filePath,
				Line:     lineNum,
				Meta:     meta,
				Origin:   basetypes.OriginTextMatched,
			})
			if handler != "" {
				meta[basetypes.MetaRouteHandlers] = []string{handler}
				if handlerNode := findFunctionNode(fileNodes, handler); handlerNode != nil {
					out[len(out)-1].SymbolID = handlerNode.ID
				}
			}
		}
	}
	if len(h.ClientAliases) > 0 {
		out = append(out, h.detectClientAliasConsumers(filePath, src, lines, fileNodes)...)
	}
	if lang == basetypes.LanguageGo {
		out = append(out, detectGoHTTPConsumers(filePath, src, lines, fileNodes)...)
	}
	return out
}

// --- Internal types ---
type httpPattern struct {
	re           *regexp.Regexp
	role         contractmodel.Role
	method       string
	methodGrp    int
	pathGrp      int
	handlerGrp   int
	receiverGrp  int
	framework    string
	frameworkFor func(string, string, string) string
	candidate    bool
	languages    []string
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
		re:           regexp.MustCompile(`([A-Za-z_]\w*)\.(?:Handle|HandleFunc)\s*\(\s*"(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+([^"]+)"\s*(?:,\s*([\w.]+))?`),
		role:         contractmodel.RoleProvider,
		receiverGrp:  1,
		methodGrp:    2,
		pathGrp:      3,
		handlerGrp:   4,
		frameworkFor: resolveGoStdlibRouterFramework,
		languages:    []string{basetypes.LanguageGo},
	},
	// Go router method calls remain low-confidence candidates and require local receiver proof.
	{
		re:           regexp.MustCompile(`([A-Za-z_]\w*)\.(Get|Post|Put|Delete|Patch|Head|Options)\s*\(\s*"([^"]+)"\s*(?:,\s*([\w.]+))?`),
		role:         contractmodel.RoleProvider,
		receiverGrp:  1,
		methodGrp:    2,
		pathGrp:      3,
		handlerGrp:   4,
		frameworkFor: resolveGoTitleCaseRouterFramework,
		candidate:    true,
		languages:    []string{basetypes.LanguageGo},
	},
	// Go fiber
	{
		re:           regexp.MustCompile(`([A-Za-z_]\w*)\.(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s*\(\s*"(/[^"]+)"\s*(?:,\s*([\w.]+))?`),
		role:         contractmodel.RoleProvider,
		receiverGrp:  1,
		methodGrp:    2,
		pathGrp:      3,
		handlerGrp:   4,
		frameworkFor: resolveGoUpperCaseRouterFramework,
		candidate:    true,
		languages:    []string{basetypes.LanguageGo},
	},
	// TS/JS express
	{
		re:         regexp.MustCompile(`(?:app|router)\.(get|post|put|delete|patch|head|options|all)\s*\(\s*['"]([^'"]+)['"]\s*(?:,\s*([\w.]+))?`),
		role:       contractmodel.RoleProvider,
		methodGrp:  1,
		pathGrp:    2,
		handlerGrp: 3,
		framework:  basetypes.FrameworkExpress,
		languages:  []string{basetypes.LanguageTypeScript, basetypes.LanguageJavaScript},
	},
	// NestJS
	{
		re:        regexp.MustCompile(`@(Get|Post|Put|Delete|Patch|Head|Options)\s*\(\s*['"]([^'"]+)['"` + "`" + `]`),
		role:      contractmodel.RoleProvider,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkNestJS,
		languages: []string{basetypes.LanguageTypeScript, basetypes.LanguageJavaScript},
	},
	// Python fastapi/flask
	{
		re:        regexp.MustCompile(`@\w+\.(get|post|put|delete|patch|head|options)\s*\(\s*['"]([^"']+)['"]`),
		role:      contractmodel.RoleProvider,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkFastAPIFlask,
		languages: []string{basetypes.LanguagePython},
	},
	// Python flask route
	{
		re:        regexp.MustCompile(`@\w+\.route\s*\(\s*['"]([^"']+)['"]`),
		role:      contractmodel.RoleProvider,
		method:    "ANY",
		pathGrp:   1,
		framework: basetypes.FrameworkFlask,
		languages: []string{basetypes.LanguagePython},
	},
	// Java Spring
	{
		re:        regexp.MustCompile(`@(Get|Post|Put|Delete|Patch)Mapping\s*\(\s*(?:value\s*=\s*)?['"]([^"']+)['"]`),
		role:      contractmodel.RoleProvider,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkSpring,
		languages: []string{basetypes.LanguageJava, basetypes.LanguageKotlin},
	},
	// Java JAX-RS
	{
		re:        regexp.MustCompile(`@(GET|POST|PUT|DELETE|PATCH)\s+@Path\s*\(\s*['"]([^"']+)['"]`),
		role:      contractmodel.RoleProvider,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkJAXRS,
		languages: []string{basetypes.LanguageJava, basetypes.LanguageKotlin},
	},
	// Go consumers
	{
		re:        regexp.MustCompile(`http\.(Get|Post|Head)\s*\(\s*"([^"]+)"\s*(?:,|\))`),
		role:      contractmodel.RoleConsumer,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkNetHTTP,
		languages: []string{basetypes.LanguageGo},
	},
	// TS/JS axios
	{
		re:        regexp.MustCompile(`axios\.(get|post|put|delete|patch)\s*\(\s*['"]([^'"]+)['"]`),
		role:      contractmodel.RoleConsumer,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkAxios,
		languages: []string{basetypes.LanguageTypeScript, basetypes.LanguageJavaScript},
	},
	// Python requests
	{
		re:        regexp.MustCompile(`requests\.(get|post|put|delete|patch)\s*\(\s*['"]([^"']+)['"]`),
		role:      contractmodel.RoleConsumer,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkRequests,
		languages: []string{basetypes.LanguagePython},
	},
	// Rust reqwest
	{
		re:        regexp.MustCompile(`reqwest::(get|post|put|delete)\s*\(\s*"([^"]+)"`),
		role:      contractmodel.RoleConsumer,
		methodGrp: 1,
		pathGrp:   2,
		framework: basetypes.FrameworkReqwest,
		languages: []string{basetypes.LanguageRust},
	},
}

// --- Helper functions ---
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
	"go":         {[]byte("http."), []byte(".Get("), []byte(".Post("), []byte(".GET("), []byte(".POST("), []byte("HandleFunc"), []byte("Handle("), []byte("Group("), []byte("NewRequest"), []byte("Client.")},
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
func (h *HTTPExtractor) detectClientAliasConsumers(filePath string, src []byte, lines []string, fileNodes []*basetypes.Node) []contractmodel.Contract {
	var out []contractmodel.Contract
	text := string(src)
	for _, alias := range h.ClientAliases {
		re := regexp.MustCompile(regexp.QuoteMeta(alias) + `\(\s*['"]` + "`" + `([^'"]+)['"]` + "`" + `\)`)
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			path := text[m[2]:m[3]]
			contractID, canonicalPath, host, external, paramNames := contractmodel.MakeHTTPConsumerContractID("CALL", path)
			lineNum := contractmodel.LineAtOffset(lines, m[0])
			symbolID := contractmodel.FindEnclosingSymbol(fileNodes, lineNum)
			meta := map[string]any{basetypes.MetaPath: canonicalPath, basetypes.MetaAlias: alias}
			if host != "" {
				meta[basetypes.MetaHTTPHost] = host
			}
			if external {
				meta[basetypes.MetaHTTPExternal] = true
			}
			if len(paramNames) > 0 {
				meta[basetypes.MetaPathParams] = paramNames
			}
			out = append(out, contractmodel.Contract{
				ID:       contractID,
				Type:     contractmodel.ContractHTTP,
				Role:     contractmodel.RoleConsumer,
				SymbolID: symbolID,
				FilePath: filePath,
				Line:     lineNum,
				Meta:     meta,
				Origin:   basetypes.OriginTextMatched,
			})
		}
	}
	return out
}

// Ensure sort is used
var _ = sort.Slice
