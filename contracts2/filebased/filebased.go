// Package filebased 提供文件系统路由契约提取功能。
// 现代前端框架的路由由文件路径决定，而非代码内容。
package filebased

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// FileBasedExtractor 检测文件系统路由定义。
type FileBasedExtractor struct{}

var _ contracts2.Extractor = (*FileBasedExtractor)(nil)

// SupportedLanguages 返回支持的语言列表。
func (e *FileBasedExtractor) SupportedLanguages() []string {
	return []string{"typescript", "javascript"}
}

// Extract 扫描文件路径中的文件系统路由模式并返回契约。
func (e *FileBasedExtractor) Extract(filePath string, src []byte, store memstore.Store) []contracts2.Contract {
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

	contractID, canonicalPath, paramNames := contracts2.MakeHTTPContractID(method, routePath)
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
	return []contracts2.Contract{{
		ID:         contractID,
		Type:       contracts2.ContractHTTP,
		Role:       contracts2.RoleProvider,
		FilePath:   filePath,
		Line:       1,
		Meta:       meta,
		Confidence: confidence,
	}}
}

// detectLang 根据文件扩展名检测语言。
func detectLang(filePath string) string {
	switch filepath.Ext(filePath) {
	case ".ts", ".tsx", ".svelte":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	}
	return ""
}

// slashPath 统一路径分隔符。
func slashPath(p string) string {
	return strings.ReplaceAll(filepath.ToSlash(p), "\\", "/")
}

// 正则: 动态段 [param], catch-all [...param], 可选 [[...param]]
var (
	nextDynamicRe   = regexp.MustCompile(`\[([^\[\]]+)\]`)
	nextCatchAllRe  = regexp.MustCompile(`\[\.\.\.([^\[\]]+)\]`)
	nextOptCatchRe  = regexp.MustCompile(`\[\[\.\.\.([^\[\]]+)\]\]`)
	remixDynamicRe  = regexp.MustCompile(`^\$(.+)$`)
)

// detectFileBasedRoute 检测文件系统路由。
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

// normalizeNextSeg 标准化 Next.js 路径段。
func normalizeNextSeg(seg string) (string, bool) {
	if strings.HasPrefix(seg, "(") && strings.HasSuffix(seg, ")") {
		return "", false // 路由组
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

// detectNextApp 检测 Next.js App Router。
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

// detectNextPages 检测 Next.js Pages Router。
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

// detectSvelteKit 检测 SvelteKit 路由。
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

// detectRemix 检测 Remix 路由。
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
	contracts2.RegisterExtractor(&FileBasedExtractor{})
}
