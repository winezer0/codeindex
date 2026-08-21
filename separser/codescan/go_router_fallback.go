package codescan

import (
	"path"
	"regexp"
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

var (
	goImportLineRe          = regexp.MustCompile(`(?m)^\s*(?:(\w+)\s+)?["']([^"']+)["']`)
	goSingleImportRe        = regexp.MustCompile(`(?m)^\s*import\s+(?:(\w+)\s+)?["']([^"']+)["']`)
	goImportBlockRe         = regexp.MustCompile(`(?ms)^\s*import\s*\((.*?)\)`)
	goReceiverConstructorRe = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*:?=\s*([A-Za-z_]\w*)\.(Default|New|NewRouter)\s*\(`)
	goReceiverTypeRe        = regexp.MustCompile(`\b([A-Za-z_]\w*)\s+\*?([A-Za-z_]\w*)\.([A-Za-z_]\w*)\b`)
	goReceiverDerivedRe     = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*:?=\s*([A-Za-z_]\w*)\.(Group|Route|With)\s*\(`)
	goFunctionLineRe        = regexp.MustCompile(`^\s*func\b`)
	goGinGroupAssignmentRe  = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*:?=\s*([A-Za-z_]\w*)\.Group\s*\(\s*"([^"]*)"`)
)

// matchGroupText returns one optional regular-expression capture without panicking on absent groups.
func matchGroupText(source string, match []int, group int) string {
	if group <= 0 || group*2+1 >= len(match) || match[group*2] < 0 {
		return ""
	}
	return source[match[group*2]:match[group*2+1]]
}

// goScopeForLine returns the smallest known Go function scope containing a route registration.
func goScopeForLine(source string, nodes []*basetypes.Node, line int) string {
	best := (*basetypes.Node)(nil)
	for _, node := range nodes {
		if node == nil || !isGoFunctionNode(node.Kind) || node.StartLine > line || node.EndLine < line {
			continue
		}
		if best == nil || node.EndLine-node.StartLine < best.EndLine-best.StartLine {
			best = node
		}
	}
	if best != nil {
		if scope := goLines(source, best.StartLine, best.EndLine); containsGoFunctionLine(scope) {
			return scope
		}
	}
	return goTextFunctionScope(source, line)
}

func containsGoFunctionLine(scope string) bool {
	for _, line := range strings.Split(scope, "\n") {
		if goFunctionLineRe.MatchString(line) {
			return true
		}
	}
	return false
}

// isGoFunctionNode reports whether a graph node can provide a local Go source scope.
func isGoFunctionNode(kind basetypes.NodeKind) bool {
	return kind == basetypes.KindFunction || kind == basetypes.KindMethod
}

// goLines extracts a one-based inclusive line range from source.
func goLines(source string, start, end int) string {
	lines := strings.Split(source, "\n")
	if start < 1 || start > len(lines) {
		return ""
	}
	if end < start || end > len(lines) {
		end = len(lines)
	}
	return strings.Join(lines[start-1:end], "\n")
}

// goTextFunctionScope provides a bounded fallback when only a file node is available.
func goTextFunctionScope(source string, line int) string {
	lines := strings.Split(source, "\n")
	target := line - 1
	if target < 0 || target >= len(lines) {
		return ""
	}
	start := -1
	for index := target; index >= 0; index-- {
		if !goFunctionLineRe.MatchString(lines[index]) {
			continue
		}
		if index == target || braceDepth(lines[index:target+1]) > 0 {
			start = index
			break
		}
	}
	if start < 0 {
		return ""
	}
	depth := 0
	end := target
	for index := start; index <= target; index++ {
		depth += strings.Count(lines[index], "{") - strings.Count(lines[index], "}")
	}
	for end+1 < len(lines) && depth > 0 {
		end++
		depth += strings.Count(lines[end], "{") - strings.Count(lines[end], "}")
	}
	return strings.Join(lines[start:end+1], "\n")
}

// braceDepth returns the approximate block depth for a bounded source range.
func braceDepth(lines []string) int {
	depth := 0
	for _, line := range lines {
		depth += strings.Count(line, "{") - strings.Count(line, "}")
	}
	return depth
}

// resolveGoTitleCaseRouterFramework proves a Go title-case router from imports and local receiver evidence.
func resolveGoTitleCaseRouterFramework(source, receiver, scope string) string {
	return resolveGoRouterFramework(source, receiver, scope, []string{"Get", "Post", "Put", "Delete", "Patch", "Head", "Options"})
}

// resolveGoStdlibRouterFramework proves a net/http ServeMux receiver locally.
func resolveGoStdlibRouterFramework(source, receiver, scope string) string {
	imports := goImportBindings(source)
	for alias, importPath := range imports {
		if _, ok := stdlib.LookupFunction(basetypes.LanguageGo, importPath, "NewServeMux"); !ok {
			continue
		}
		if receiver == alias || goReceiverProven(scope, receiver, alias, []string{"ServeMux"}, 0) {
			return basetypes.FrameworkNetHTTP
		}
		newMux := regexp.MustCompile(`\b` + regexp.QuoteMeta(receiver) + `\s*:?=\s*` + regexp.QuoteMeta(alias) + `\.NewServeMux\s*\(`)
		if newMux.MatchString(scope) {
			return basetypes.FrameworkNetHTTP
		}
	}
	return ""
}

// resolveGoUpperCaseRouterFramework proves a Go upper-case router from imports and local receiver evidence.
func resolveGoUpperCaseRouterFramework(source, receiver, scope string) string {
	return resolveGoRouterFramework(source, receiver, scope, []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"})
}

// goGinContractPath resolves statically assigned Gin group prefixes for a route contract.
func goGinContractPath(routePath, receiver, scope string) string {
	prefixes := make(map[string]string)
	for _, match := range goGinGroupAssignmentRe.FindAllStringSubmatch(scope, -1) {
		prefixes[match[1]] = joinGoRoutePath(prefixes[match[2]], match[3])
	}
	for i := 0; i < 8; i++ {
		changed := false
		for _, match := range goGinGroupAssignmentRe.FindAllStringSubmatch(scope, -1) {
			prefix := joinGoRoutePath(prefixes[match[2]], match[3])
			if prefixes[match[1]] != prefix {
				prefixes[match[1]] = prefix
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return joinGoRoutePath(prefixes[receiver], routePath)
}

func joinGoRoutePath(prefix, routePath string) string {
	if prefix == "" {
		return routePath
	}
	if routePath == "" {
		return prefix
	}
	return strings.TrimRight(prefix, "/") + "/" + strings.TrimLeft(routePath, "/")
}

// resolveGoRouterFramework resolves a router only when the receiver is locally tied to an imported framework.
func resolveGoRouterFramework(source, receiver, scope string, _ []string) string {
	if receiver == "" || scope == "" {
		return ""
	}
	imports := goImportBindings(source)
	frameworks := []struct {
		name  string
		path  string
		types []string
	}{
		{basetypes.FrameworkGin, "github.com/gin-gonic/gin", []string{"Engine"}},
		{basetypes.FrameworkEcho, "github.com/labstack/echo", []string{"Echo"}},
		{basetypes.FrameworkChi, "github.com/go-chi/chi", []string{"Router", "Mux"}},
		{basetypes.FrameworkFiber, "github.com/gofiber/fiber", []string{"App"}},
	}
	for _, framework := range frameworks {
		for alias, importPath := range imports {
			if !goImportPathMatches(importPath, framework.path) {
				continue
			}
			if goReceiverProven(scope, receiver, alias, framework.types, 0) {
				return framework.name
			}
		}
	}
	return ""
}

// goImportBindings extracts import aliases without using import presence as receiver proof.
func goImportBindings(source string) map[string]string {
	bindings := make(map[string]string)
	for _, match := range goSingleImportRe.FindAllStringSubmatch(source, -1) {
		bindings[goImportAlias(match[1], match[2])] = match[2]
	}
	for _, block := range goImportBlockRe.FindAllStringSubmatch(source, -1) {
		for _, match := range goImportLineRe.FindAllStringSubmatch(block[1], -1) {
			bindings[goImportAlias(match[1], match[2])] = match[2]
		}
	}
	return bindings
}

// goImportAlias returns the declared alias or the package name for a default import.
func goImportAlias(alias, importPath string) string {
	if alias != "" {
		return alias
	}
	switch {
	case goImportPathMatches(importPath, "github.com/gin-gonic/gin"):
		return "gin"
	case goImportPathMatches(importPath, "github.com/labstack/echo"):
		return "echo"
	case goImportPathMatches(importPath, "github.com/go-chi/chi"):
		return "chi"
	case goImportPathMatches(importPath, "github.com/gofiber/fiber"):
		return "fiber"
	}
	return path.Base(importPath)
}

// goImportPathMatches accepts an exact module path or its numeric major-version suffix.
func goImportPathMatches(importPath, base string) bool {
	if importPath == base {
		return true
	}
	suffix := strings.TrimPrefix(importPath, base+"/v")
	if suffix == importPath || suffix == "" {
		return false
	}
	for _, char := range suffix {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// goReceiverProven follows a bounded local constructor, parameter, or group derivation chain.
func goReceiverProven(scope, receiver, packageAlias string, typeNames []string, depth int) bool {
	if receiver == "" || packageAlias == "" || depth > 4 {
		return false
	}
	for _, match := range goReceiverConstructorRe.FindAllStringSubmatch(scope, -1) {
		if match[1] == receiver && match[2] == packageAlias {
			return true
		}
	}
	for _, match := range goReceiverTypeRe.FindAllStringSubmatch(scope, -1) {
		if match[1] != receiver || match[2] != packageAlias {
			continue
		}
		for _, typeName := range typeNames {
			if match[3] == typeName {
				return true
			}
		}
	}
	for _, match := range goReceiverDerivedRe.FindAllStringSubmatch(scope, -1) {
		if match[1] == receiver && goReceiverProven(scope, match[2], packageAlias, typeNames, depth+1) {
			return true
		}
	}
	return false
}
