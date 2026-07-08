package languages

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

var (
	vueScriptRe   = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	vueLangAttrRe = regexp.MustCompile(`(?i)\blang\s*=\s*["']([a-z]+)["']`)
)

// VueExtractor extracts Vue single-file components. Each .vue file becomes a
// file node plus one always-exported component node, and every <script> /
// <script setup> block is carved out and delegated to the TypeScript or
// JavaScript extractor (per its lang attribute) so the component's real logic —
// functions, imports, calls — lands in the graph rebased into host-file
// coordinates. Without this, a .vue file's script is effectively un-indexed.
type VueExtractor struct {
	ts *TypeScriptExtractor
	js *JavaScriptExtractor
}

// NewVueExtractor constructs a Vue SFC extractor.
func NewVueExtractor() *VueExtractor {
	return &VueExtractor{ts: NewTypeScriptExtractor(), js: NewJavaScriptExtractor()}
}

func (e *VueExtractor) Language() string     { return "vue" }
func (e *VueExtractor) Extensions() []string { return []string{".vue"} }

func (e *VueExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	result := &basetypes.ExtractionResult{}
	lineCount := 1 + strings.Count(string(src), "\n")

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: lineCount, Language: "vue",
	}
	result.Nodes = append(result.Nodes, fileNode)

	// One always-exported component node per SFC, named after the file, so a
	// parent component's <ChildComponent/> usage has a target to resolve to.
	componentName := vueComponentName(filePath)
	componentID := filePath + "::" + componentName
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: componentID, Kind: basetypes.KindType, Name: componentName,
		FilePath: filePath, StartLine: 1, EndLine: lineCount, Language: "vue",
		Meta: map[string]any{"component": true, "exported": true},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: componentID, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: 1,
	})

	// Carve every <script> / <script setup> block and delegate to the matching
	// embedded-language extractor, rebased into host-file coordinates.
	for _, m := range vueScriptRe.FindAllSubmatchIndex(src, -1) {
		attrs := src[m[2]:m[3]]
		contentStart, contentEnd := m[4], m[5]
		if contentStart < 0 {
			continue
		}
		content := src[contentStart:contentEnd]
		lineOffset := strings.Count(string(src[:contentStart]), "\n")
		var delegate basetypes.Extractor = e.js
		if vueScriptIsTypeScript(attrs) {
			delegate = e.ts
		}
		delegateInlineScriptSlice(delegate, content, lineOffset, filePath, fileNode.ID, "vue", result)
	}
	mineTemplateComponentUsages(src, filePath, componentID, result)
	applyFrameworkTemplatePasses(src, filePath, componentID, "vue", result)
	return result, nil
}

// vueScriptIsTypeScript reports whether a <script> tag's attributes declare a
// TypeScript dialect.
func vueScriptIsTypeScript(attrs []byte) bool {
	m := vueLangAttrRe.FindSubmatch(attrs)
	if m == nil {
		return false
	}
	switch strings.ToLower(string(m[1])) {
	case "ts", "tsx", "typescript":
		return true
	}
	return false
}

// vueComponentName derives the component name from the file name (Counter.vue ->
// Counter).
func vueComponentName(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
