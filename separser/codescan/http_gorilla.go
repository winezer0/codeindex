package codescan

import (
	"context"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

var (
	goGorillaConstructorRe    = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*:?=\s*([A-Za-z_]\w*)\.NewRouter\s*\(`)
	goGorillaTypedRouterRe    = regexp.MustCompile(`\b([A-Za-z_]\w*)\s+\*?([A-Za-z_]\w*)\.Router\b`)
	goGorillaSubrouterRe      = regexp.MustCompile("\\b([A-Za-z_]\\w*)\\s*:?=\\s*([A-Za-z_]\\w*)\\.PathPrefix\\s*\\(\\s*[\\\"`]([^\\\"`]+)[\\\"`]\\s*\\)\\.Subrouter\\s*\\(")
	goGorillaRouteRe          = regexp.MustCompile(`\b([A-Za-z_]\w*)\.(HandleFunc|Handle)\s*\(`)
	goGorillaMethodsRe        = regexp.MustCompile(`^\s*\.Methods\s*\(([^)]*)\)`)
	goGorillaMethodRe         = regexp.MustCompile(`["']([A-Za-z]+)["']`)
	goGorillaStringRe         = regexp.MustCompile("^[\\\"`]([^\\\"`]*)[\\\"`]$")
	goGorillaQualifiedIdentRe = regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*$`)
)

// detectGoGorillaMuxRoutes extracts statically known Gorilla mux provider contracts.
func detectGoGorillaMuxRoutes(ctx context.Context, filePath string, src []byte, fileNodes []*basetypes.Node, store memstore.ContextStore) []contractmodel.Contract {
	text := string(src)
	imports := goImportBindings(text)
	if !hasGoGorillaMuxImport(imports) {
		return nil
	}
	routers := goGorillaRouterSymbols(text, imports)
	prefixes := goGorillaSubrouterPrefixes(text, routers)
	lines := strings.Split(text, "\n")
	var out []contractmodel.Contract
	for _, match := range goGorillaRouteRe.FindAllStringIndex(text, -1) {
		receiverMatch := goGorillaRouteRe.FindStringSubmatch(text[match[0]:match[1]])
		if len(receiverMatch) != 3 || !routers[receiverMatch[1]] {
			continue
		}
		open := match[1] - 1
		args := goGorillaCallArgs(text, open)
		parts := splitGoGorillaArgs(args)
		if len(parts) < 2 {
			continue
		}
		routePath := parseGoGorillaString(parts[0])
		if routePath == "" || !strings.HasPrefix(routePath, "/") {
			continue
		}
		handlers := goGorillaHandlers(parts[1:])
		methods := goGorillaMethods(text[open+len(args)+2:])
		if len(methods) == 0 {
			methods = []string{"ANY"}
		}
		line := contractmodel.LineAtOffset(lines, match[0])
		if hasParserRouteAtLine(ctx, store, filePath, line, basetypes.FrameworkGorillaMux, "") {
			continue
		}
		path := joinGoRoutePath(prefixes[receiverMatch[1]], routePath)
		for _, method := range methods {
			contractID, canonicalPath, params := contractmodel.MakeHTTPContractID(method, path)
			meta := map[string]any{
				basetypes.MetaMethod:                method,
				basetypes.MetaPath:                  canonicalPath,
				basetypes.MetaFramework:             basetypes.FrameworkGorillaMux,
				basetypes.MetaLanguage:              basetypes.LanguageGo,
				basetypes.MetaRouterResolutionState: basetypes.RouterResolutionCandidate,
				basetypes.MetaRouterFrameworkProof:  "import_receiver_scope",
			}
			if len(params) > 0 {
				meta[basetypes.MetaPathParams] = params
			}
			if len(handlers) > 0 {
				meta[basetypes.MetaRouteHandlers] = handlers
			}
			contract := contractmodel.Contract{
				ID: contractID, Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
				FilePath: filePath, Line: line, Meta: meta, Origin: basetypes.OriginTextMatched,
			}
			if len(handlers) > 0 {
				if handlerNode := findFunctionNode(fileNodes, handlers[len(handlers)-1]); handlerNode != nil {
					contract.SymbolID = handlerNode.ID
				}
			}
			out = append(out, contract)
		}
	}
	return out
}

func hasGoGorillaMuxImport(imports map[string]string) bool {
	for _, importPath := range imports {
		if goImportPathMatches(importPath, "github.com/gorilla/mux") {
			return true
		}
	}
	return false
}

func goGorillaRouterSymbols(source string, imports map[string]string) map[string]bool {
	routers := make(map[string]bool)
	for _, match := range goGorillaConstructorRe.FindAllStringSubmatch(source, -1) {
		routers[match[1]] = true
	}
	for alias, importPath := range imports {
		if !goImportPathMatches(importPath, "github.com/gorilla/mux") {
			continue
		}
		typed := regexp.MustCompile(`\b([A-Za-z_]\w*)\s+\*?` + regexp.QuoteMeta(alias) + `\.Router\b`)
		for _, match := range typed.FindAllStringSubmatch(source, -1) {
			routers[match[1]] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, match := range goGorillaSubrouterRe.FindAllStringSubmatch(source, -1) {
			if routers[match[2]] && !routers[match[1]] {
				routers[match[1]] = true
				changed = true
			}
		}
	}
	return routers
}

func goGorillaSubrouterPrefixes(source string, routers map[string]bool) map[string]string {
	prefixes := make(map[string]string)
	for changed := true; changed; {
		changed = false
		for _, match := range goGorillaSubrouterRe.FindAllStringSubmatch(source, -1) {
			if !routers[match[2]] {
				continue
			}
			prefix := joinGoRoutePath(prefixes[match[2]], match[3])
			if prefixes[match[1]] != prefix {
				prefixes[match[1]] = prefix
				changed = true
			}
		}
	}
	return prefixes
}

func goGorillaCallArgs(source string, open int) string {
	if open < 0 || open >= len(source) || source[open] != '(' {
		return ""
	}
	depth := 0
	for index := open; index < len(source); index++ {
		switch source[index] {
		case '(', '[', '{':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return source[open+1 : index]
			}
		case '"', '\'', '`':
			quote := source[index]
			index++
			for index < len(source) && source[index] != quote {
				if source[index] == '\\' && quote != '`' {
					index++
				}
				index++
			}
		}
	}
	return ""
}

func splitGoGorillaArgs(source string) []string {
	var parts []string
	depth, start := 0, 0
	for index, char := range source {
		switch char {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, source[start:index])
				start = index + 1
			}
		}
	}
	return append(parts, source[start:])
}

func goGorillaHandlers(parts []string) []string {
	var handlers []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "func") || strings.HasPrefix(part, "\"") || strings.HasPrefix(part, "`") {
			continue
		}
		if index := strings.IndexByte(part, '('); index >= 0 {
			part = strings.TrimSpace(part[index+1:])
			part = strings.TrimSuffix(part, ")")
		}
		if goGorillaQualifiedIdentRe.MatchString(part) {
			handlers = append(handlers, part)
		}
	}
	return handlers
}

func goGorillaMethods(source string) []string {
	match := goGorillaMethodsRe.FindStringSubmatch(source)
	if len(match) != 2 {
		return nil
	}
	var methods []string
	for _, method := range goGorillaMethodRe.FindAllStringSubmatch(match[1], -1) {
		methods = append(methods, strings.ToUpper(method[1]))
	}
	return methods
}

func parseGoGorillaString(value string) string {
	match := goGorillaStringRe.FindStringSubmatch(strings.TrimSpace(value))
	if len(match) != 2 {
		return ""
	}
	return match[1]
}
