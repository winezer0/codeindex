// Package cfgscan provides file-system route contract extraction.
// Modern frontend framework routes are determined by file paths, not code content.
package cfgscan

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	detect "github.com/winezer0/parser/langmeta/detect"
	"github.com/winezer0/parser/memstore"
)

// FileBasedExtractor detects file-system route definitions.
type FileBasedExtractor struct{}

// SupportedLanguages returns the list of supported languages.
func (e *FileBasedExtractor) SupportedLanguages() []string {
	return []string{basetypes.LanguageTypeScript, basetypes.LanguageJavaScript}
}

// Extract scans file-system route patterns in file paths and returns contracts.
func (e *FileBasedExtractor) Extract(ctx context.Context, filePath string, src []byte, store memstore.ContextStore) []contractmodel.Contract {
	lang, _ := detect.DetectFile(filePath, src)
	if lang != basetypes.LanguageTypeScript && lang != basetypes.LanguageJavaScript {
		return nil
	}
	framework, routePath, method, pattern := detectFileBasedRoute(filePath, src)
	if routePath == "" {
		return nil
	}
	contractID, canonicalPath, paramNames := contractmodel.MakeHTTPContractID(method, routePath)
	meta := map[string]any{
		basetypes.MetaPath:        canonicalPath,
		basetypes.MetaMethod:      method,
		basetypes.MetaFramework:   framework,
		basetypes.MetaLanguage:    lang,
		basetypes.MetaRouteType:   "file_based",
		basetypes.MetaFilePattern: pattern,
	}
	if len(paramNames) > 0 {
		meta[basetypes.MetaPathParams] = paramNames
	}
	return []contractmodel.Contract{{
		ID:       contractID,
		Type:     contractmodel.ContractHTTP,
		Role:     contractmodel.RoleProvider,
		FilePath: filePath,
		Line:     1,
		Meta:     meta,
		Origin:   basetypes.OriginTextMatched,
	}}
}

// slashPath normalizes path separators.
func slashPath(p string) string {
	return strings.ReplaceAll(filepath.ToSlash(p), "\\", "/")
}

// Regex: dynamic segment [param], catch-all [...param], optional [[...param]]
var (
	nextDynamicRe  = regexp.MustCompile(`\[([^\[\]]+)\]`)
	nextCatchAllRe = regexp.MustCompile(`\[\.\.\.([^\[\]]+)\]`)
	nextOptCatchRe = regexp.MustCompile(`\[\[\.\.\.([^\[\]]+)\]\]`)
	remixDynamicRe = regexp.MustCompile(`^\$(.+)$`)
)

// detectFileBasedRoute detects file-system routes.
func detectFileBasedRoute(filePath string, src []byte) (framework, routePath, method, pattern string) {
	p := slashPath(filePath)
	segs := strings.Split(p, "/")
	if len(segs) < 2 {
		return "", "", "", ""
	}
	if len(segs) >= 2 && segs[0] == "src" && (segs[1] == "pages" || segs[1] == "app") {
		segs = segs[1:]
	}
	// Remix: app/routes/...
	if len(segs) >= 2 && segs[0] == "app" && segs[1] == "routes" {
		return detectRemix(segs[2:])
	}
	// Next.js Pages: pages/...
	if segs[0] == "pages" {
		framework, routePath, method, pattern = detectNextPages(segs[1:])
		if framework == basetypes.FrameworkNextJSPages && strings.HasPrefix(routePath, "/api") {
			method = inferNextPagesAPIMethod(src, method)
		}
		return framework, routePath, method, pattern
	}
	// SvelteKit: src/routes/...
	if len(segs) >= 2 && segs[0] == "src" && segs[1] == "routes" {
		return detectSvelteKit(segs[2:])
	}
	// Next.js App: app/...
	if segs[0] == "app" {
		return detectNextApp(segs[1:])
	}
	return "", "", "", ""
}

var nextPagesMethodRe = regexp.MustCompile(`(?i)(?:export\s+(?:async\s+)?function\s+|(?:req|request)\.method\s*={2,3}\s*["'])(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)["']?`)

// inferNextPagesAPIMethod infers one HTTP method from a Pages API handler when unambiguous.
func inferNextPagesAPIMethod(src []byte, fallback string) string {
	seen := make(map[string]struct{})
	for _, match := range nextPagesMethodRe.FindAllStringSubmatch(string(src), -1) {
		method := strings.ToUpper(match[1])
		seen[method] = struct{}{}
	}
	if len(seen) != 1 {
		return fallback
	}
	for method := range seen {
		return method
	}
	return fallback
}

// normalizeNextSeg normalizes a Next.js path segment.
func normalizeNextSeg(seg string) (string, bool) {
	if strings.HasPrefix(seg, "(") && strings.HasSuffix(seg, ")") {
		return "", false // Route group
	}
	if m := nextOptCatchRe.FindStringSubmatch(seg); m != nil {
		return "{**" + m[1] + "}", true
	}
	if m := nextCatchAllRe.FindStringSubmatch(seg); m != nil {
		return "{**" + m[1] + "}", true
	}
	if m := nextDynamicRe.FindStringSubmatch(seg); m != nil {
		return "{" + m[1] + "}", true
	}
	return seg, true
}

// detectNextApp detects Next.js App Router.
func detectNextApp(segs []string) (framework, routePath, method, pattern string) {
	if len(segs) < 1 {
		return "", "", "", ""
	}
	last := segs[len(segs)-1]
	var isRoute bool
	if strings.HasPrefix(last, "page.") && isJSExt(last) {
		pattern = "page"
	} else if strings.HasPrefix(last, "route.") && isJSExt(last) {
		pattern = "route"
		isRoute = true
	} else {
		return "", "", "", ""
	}
	pathSegs := make([]string, 0)
	for _, s := range segs[:len(segs)-1] {
		ns, ok := normalizeNextSeg(s)
		if ok {
			pathSegs = append(pathSegs, ns)
		}
	}
	method = "GET"
	if isRoute {
		method = "ANY"
	}
	return basetypes.FrameworkNextJSApp, "/" + strings.Join(pathSegs, "/"), method, pattern
}

// detectNextPages detects Next.js Pages Router.
func detectNextPages(segs []string) (framework, routePath, method, pattern string) {
	if len(segs) < 1 {
		return "", "", "", ""
	}
	last := segs[len(segs)-1]
	if !isJSExt(last) {
		return "", "", "", ""
	}
	isAPI := len(segs) >= 2 && segs[0] == "api"
	name := strings.TrimSuffix(last, filepath.Ext(last))
	method = "GET"
	if isAPI {
		method = "ANY"
	}
	if name == "index" {
		pattern = "index"
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		return basetypes.FrameworkNextJSPages, "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	if name == "[...all]" || strings.HasPrefix(name, "[...") {
		pattern = "catch-all"
		ns, _ := normalizeNextSeg(name)
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		pathSegs = append(pathSegs, ns)
		return basetypes.FrameworkNextJSPages, "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	if strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
		pattern = "dynamic"
		ns, _ := normalizeNextSeg(name)
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		pathSegs = append(pathSegs, ns)
		return basetypes.FrameworkNextJSPages, "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	if isAPI {
		pattern = "api"
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		pathSegs = append(pathSegs, name)
		return basetypes.FrameworkNextJSPages, "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	return "", "", "", ""
}
func normalizeNextPagesSegs(segs []string) []string {
	out := make([]string, 0, len(segs))
	for _, s := range segs {
		if s == "api" {
			out = append(out, "api")
			continue
		}
		ns, ok := normalizeNextSeg(s)
		if ok {
			out = append(out, ns)
		}
	}
	return out
}

// detectSvelteKit detects SvelteKit routes.
func detectSvelteKit(segs []string) (framework, routePath, method, pattern string) {
	if len(segs) < 1 {
		return "", "", "", ""
	}
	last := segs[len(segs)-1]
	if strings.HasPrefix(last, "+page.") {
		pattern = "+page"
	} else if strings.HasPrefix(last, "+server.") {
		pattern = "+server"
	} else {
		return "", "", "", ""
	}
	method = "GET"
	if strings.HasPrefix(last, "+server.") {
		method = "ANY"
	}
	pathSegs := make([]string, 0)
	for _, s := range segs[:len(segs)-1] {
		ns, ok := normalizeNextSeg(s)
		if ok {
			pathSegs = append(pathSegs, ns)
		}
	}
	return basetypes.FrameworkSvelteKit, "/" + strings.Join(pathSegs, "/"), method, pattern
}

// detectRemix detects Remix routes.
func detectRemix(segs []string) (framework, routePath, method, pattern string) {
	if len(segs) < 1 {
		return "", "", "", ""
	}
	last := segs[len(segs)-1]
	if !isJSExt(last) {
		return "", "", "", ""
	}
	name := strings.TrimSuffix(last, filepath.Ext(last))
	pathSegs := make([]string, 0)
	for _, s := range segs[:len(segs)-1] {
		pathSegs = append(pathSegs, s)
	}
	switch {
	case name == "_index":
		pattern = "_index"
		return basetypes.FrameworkRemix, "/" + strings.Join(pathSegs, "/"), "GET", pattern
	case name == "$":
		pattern = "splat"
		pathSegs = append(pathSegs, "*")
		return basetypes.FrameworkRemix, "/" + strings.Join(pathSegs, "/"), "GET", pattern
	case remixDynamicRe.MatchString(name):
		pattern = "dynamic"
		m := remixDynamicRe.FindStringSubmatch(name)
		pathSegs = append(pathSegs, "{"+m[1]+"}")
		return basetypes.FrameworkRemix, "/" + strings.Join(pathSegs, "/"), "GET", pattern
	default:
		pattern = "page"
		pathSegs = append(pathSegs, name)
		return basetypes.FrameworkRemix, "/" + strings.Join(pathSegs, "/"), "GET", pattern
	}
}
func isJSExt(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".svelte"
}

// Ensure basetypes is used.
var _ = basetypes.KindContract
