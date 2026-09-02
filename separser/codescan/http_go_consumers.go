package codescan

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

var (
	goHTTPClientCallRe = regexp.MustCompile(`\b([A-Za-z_]\w*)\.(Get|Post|Head)\s*\(\s*"([^"]+)"\s*(?:,|\))`)
	goHTTPRequestRe    = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*(?:,\s*[A-Za-z_]\w*)?\s*:?=\s*([A-Za-z_]\w*)\.NewRequest(?:WithContext)?\s*\(([^\n]*)\)`)
	goHTTPDoRe         = regexp.MustCompile(`\b([A-Za-z_]\w*)\.Do\s*\(\s*([A-Za-z_]\w*)\s*\)`)
)

// detectGoHTTPConsumers extracts statically identifiable net/http client calls.
func detectGoHTTPConsumers(filePath string, src []byte, lines []string, nodes []*basetypes.Node) []contractmodel.Contract {
	text := string(src)
	imports := goImportBindings(text)
	var out []contractmodel.Contract
	for _, match := range goHTTPClientCallRe.FindAllStringSubmatchIndex(text, -1) {
		receiver := text[match[2]:match[3]]
		if !hasNetHTTPImport(imports) || !goHTTPClientReceiver(text, receiver) {
			continue
		}
		method := strings.ToUpper(text[match[4]:match[5]])
		path := text[match[6]:match[7]]
		out = append(out, makeGoHTTPConsumer(filePath, lines, nodes, match[0], method, path))
	}
	for _, match := range goHTTPRequestRe.FindAllStringSubmatchIndex(text, -1) {
		requestName := text[match[2]:match[3]]
		packageAlias := text[match[4]:match[5]]
		if !isNetHTTPAlias(imports, packageAlias) {
			continue
		}
		args := text[match[6]:match[7]]
		method, path, ok := parseGoNewRequestArgs(args, packageAlias)
		if !ok || !goRequestIsConsumed(text, requestName, match[0]) {
			continue
		}
		out = append(out, makeGoHTTPConsumer(filePath, lines, nodes, match[0], method, path))
	}
	return out
}
func isNetHTTPAlias(imports map[string]string, alias string) bool {
	_, ok := stdlib.LookupFunction(basetypes.LanguageGo, imports[alias], "Get")
	return ok
}
func hasNetHTTPImport(imports map[string]string) bool {
	for _, importPath := range imports {
		if _, ok := stdlib.LookupFunction(basetypes.LanguageGo, importPath, "NewRequest"); ok {
			return true
		}
	}
	return false
}
func goHTTPClientReceiver(source, receiver string) bool {
	if receiver == "" {
		return false
	}
	for alias, importPath := range goImportBindings(source) {
		if _, ok := stdlib.LookupReceiverMethod(basetypes.LanguageGo, importPath, "Client", "Do"); !ok {
			continue
		}
		if goReceiverProven(source, receiver, alias, []string{"Client"}, 0) {
			return true
		}
		assignment := regexp.MustCompile(`\b` + regexp.QuoteMeta(receiver) + `\s*:?=\s*&?` + regexp.QuoteMeta(alias) + `\.Client\s*\{`)
		if assignment.MatchString(source) {
			return true
		}
	}
	return false
}
func parseGoNewRequestArgs(args, packageAlias string) (string, string, bool) {
	parts := splitGoCallArgs(args)
	if len(parts) < 2 {
		return "", "", false
	}
	methodExpr, pathExpr := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if strings.HasSuffix(methodExpr, ".Background") || strings.HasSuffix(methodExpr, ".TODO") || strings.HasSuffix(methodExpr, ")") {
		if len(parts) < 3 {
			return "", "", false
		}
		methodExpr, pathExpr = strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
	}
	if strings.HasSuffix(methodExpr, ".MethodGet") {
		methodExpr = "GET"
	} else if strings.HasSuffix(methodExpr, ".MethodPost") {
		methodExpr = "POST"
	} else if strings.HasSuffix(methodExpr, ".MethodPut") {
		methodExpr = "PUT"
	} else if strings.HasSuffix(methodExpr, ".MethodDelete") {
		methodExpr = "DELETE"
	} else if strings.HasSuffix(methodExpr, ".MethodPatch") {
		methodExpr = "PATCH"
	} else if strings.HasPrefix(methodExpr, `"`) && strings.HasSuffix(methodExpr, `"`) {
		methodExpr = strings.Trim(methodExpr, `"`)
	} else {
		return "", "", false
	}
	if !strings.HasPrefix(pathExpr, `"`) || !strings.HasSuffix(pathExpr, `"`) {
		return "", "", false
	}
	if packageAlias == "" {
		return "", "", false
	}
	return strings.ToUpper(methodExpr), strings.Trim(pathExpr, `"`), true
}
func splitGoCallArgs(args string) []string {
	var parts []string
	depth := 0
	start := 0
	for i, r := range args {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, args[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, args[start:])
}
func goRequestIsConsumed(source, requestName string, requestOffset int) bool {
	for _, match := range goHTTPDoRe.FindAllStringSubmatchIndex(source, -1) {
		receiver := source[match[2]:match[3]]
		if match[0] < requestOffset || source[match[4]:match[5]] != requestName || !goHTTPClientReceiver(source, receiver) {
			continue
		}
		return true
	}
	return false
}
func makeGoHTTPConsumer(filePath string, lines []string, nodes []*basetypes.Node, offset int, method, path string) contractmodel.Contract {
	contractID, canonicalPath, host, external, params := contractmodel.MakeHTTPConsumerContractID(method, path)
	line := contractmodel.LineAtOffset(lines, offset)
	meta := map[string]any{
		basetypes.MetaMethod:    method,
		basetypes.MetaPath:      canonicalPath,
		basetypes.MetaFramework: basetypes.FrameworkNetHTTP,
		basetypes.MetaLanguage:  basetypes.LanguageGo,
	}
	if host != "" {
		meta[basetypes.MetaHTTPHost] = host
	}
	if external {
		meta[basetypes.MetaHTTPExternal] = true
	}
	if len(params) > 0 {
		meta[basetypes.MetaPathParams] = params
	}
	return contractmodel.Contract{
		ID:       contractID,
		Type:     contractmodel.ContractHTTP,
		Role:     contractmodel.RoleConsumer,
		SymbolID: contractmodel.FindEnclosingSymbol(nodes, line),
		FilePath: filePath,
		Language: basetypes.LanguageGo,
		Line:     line,
		Meta:     meta,
		Origin:   basetypes.OriginTextMatched,
	}
}
