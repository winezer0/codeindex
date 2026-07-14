// Package filebased 鎻愪緵鏂囦欢绯荤粺璺敱濂戠害鎻愬彇鍔熻兘銆?
// 鐜颁唬鍓嶇妗嗘灦鐨勮矾鐢辩敱鏂囦欢璺緞鍐冲畾锛岃€岄潪浠ｇ爜鍐呭銆?
package cfgscan

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// FileBasedExtractor 妫€娴嬫枃浠剁郴缁熻矾鐢卞畾涔夈€?
type FileBasedExtractor struct{}

var _ contracts3.Extractor = (*FileBasedExtractor)(nil)

// SupportedLanguages 杩斿洖鏀寔鐨勮瑷€鍒楄〃銆?
func (e *FileBasedExtractor) SupportedLanguages() []string {
	return []string{"typescript", "javascript"}
}

// Extract 鎵弿鏂囦欢璺緞涓殑鏂囦欢绯荤粺璺敱妯″紡骞惰繑鍥炲绾︺€?
func (e *FileBasedExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts3.Contract {
	lang := detectLang(filePath)
	if lang != "typescript" && lang != "javascript" {
		return nil
	}

	framework, routePath, method, pattern := detectFileBasedRoute(filePath)
	if routePath == "" {
		return nil
	}

	confidence := 0.95
	if method == "ANY" {
		confidence = 0.9
	}

	contractID, canonicalPath, paramNames := contracts3.MakeHTTPContractID(method, routePath)
	meta := map[string]any{
		"path":         canonicalPath,
		"method":       method,
		"framework":    framework,
		"language":     lang,
		"route_type":   "file_based",
		"file_pattern": pattern,
	}
	if len(paramNames) > 0 {
		meta["path_params"] = paramNames
	}
	return []contracts3.Contract{{
		ID:         contractID,
		Type:       contracts3.ContractHTTP,
		Role:       contracts3.RoleProvider,
		FilePath:   filePath,
		Line:       1,
		Meta:       meta,
		Confidence: confidence,
	}}
}

// detectLang 鏍规嵁鏂囦欢鎵╁睍鍚嶆娴嬭瑷€銆?
func detectLang(filePath string) string {
	switch filepath.Ext(filePath) {
	case ".ts", ".tsx", ".svelte":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	}
	return ""
}

// slashPath 缁熶竴璺緞鍒嗛殧绗︺€?
func slashPath(p string) string {
	return strings.ReplaceAll(filepath.ToSlash(p), "\\", "/")
}

// 姝ｅ垯: 鍔ㄦ€佹 [param], catch-all [...param], 鍙€?[[...param]]
var (
	nextDynamicRe   = regexp.MustCompile(`\[([^\[\]]+)\]`)
	nextCatchAllRe  = regexp.MustCompile(`\[\.\.\.([^\[\]]+)\]`)
	nextOptCatchRe  = regexp.MustCompile(`\[\[\.\.\.([^\[\]]+)\]\]`)
	remixDynamicRe  = regexp.MustCompile(`^\$(.+)$`)
)

// detectFileBasedRoute 妫€娴嬫枃浠剁郴缁熻矾鐢便€?
func detectFileBasedRoute(filePath string) (framework, routePath, method, pattern string) {
	p := slashPath(filePath)
	segs := strings.Split(p, "/")
	if len(segs) < 2 {
		return "", "", "", ""
	}

	// Remix: app/routes/...
	if len(segs) >= 2 && segs[0] == "app" && segs[1] == "routes" {
		return detectRemix(segs[2:])
	}
	// Next.js Pages: pages/...
	if segs[0] == "pages" {
		return detectNextPages(segs[1:])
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

// normalizeNextSeg 鏍囧噯鍖?Next.js 璺緞娈点€?
func normalizeNextSeg(seg string) (string, bool) {
	if strings.HasPrefix(seg, "(") && strings.HasSuffix(seg, ")") {
		return "", false // 璺敱缁?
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

// detectNextApp 妫€娴?Next.js App Router銆?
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
	return "next.js-app", "/" + strings.Join(pathSegs, "/"), method, pattern
}

// detectNextPages 妫€娴?Next.js Pages Router銆?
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
		return "next.js-pages", "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	if name == "[...all]" || strings.HasPrefix(name, "[...") {
		pattern = "catch-all"
		ns, _ := normalizeNextSeg(name)
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		pathSegs = append(pathSegs, ns)
		return "next.js-pages", "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	if strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
		pattern = "dynamic"
		ns, _ := normalizeNextSeg(name)
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		pathSegs = append(pathSegs, ns)
		return "next.js-pages", "/" + strings.Join(pathSegs, "/"), method, pattern
	}
	if isAPI {
		pattern = "api"
		pathSegs := normalizeNextPagesSegs(segs[:len(segs)-1])
		pathSegs = append(pathSegs, name)
		return "next.js-pages", "/" + strings.Join(pathSegs, "/"), method, pattern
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

// detectSvelteKit 妫€娴?SvelteKit 璺敱銆?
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
	return "sveltekit", "/" + strings.Join(pathSegs, "/"), method, pattern
}

// detectRemix 妫€娴?Remix 璺敱銆?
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
		return "remix", "/" + strings.Join(pathSegs, "/"), "GET", pattern
	case name == "$":
		pattern = "splat"
		pathSegs = append(pathSegs, "*")
		return "remix", "/" + strings.Join(pathSegs, "/"), "GET", pattern
	case remixDynamicRe.MatchString(name):
		pattern = "dynamic"
		m := remixDynamicRe.FindStringSubmatch(name)
		pathSegs = append(pathSegs, "{"+m[1]+"}")
		return "remix", "/" + strings.Join(pathSegs, "/"), "GET", pattern
	default:
		pattern = "page"
		pathSegs = append(pathSegs, name)
		return "remix", "/" + strings.Join(pathSegs, "/"), "GET", pattern
	}
}

func isJSExt(name string) bool {
	ext := filepath.Ext(name)
	return ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".svelte"
}

// Ensure basetypes is used.
var _ = basetypes.KindContract


func init() {
	contracts3.RegisterExtractor(&FileBasedExtractor{})
}