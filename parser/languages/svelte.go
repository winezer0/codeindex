package languages

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// SvelteExtractor extracts Svelte components: a file node plus one always-exported
// component node, with every <script> / <script context="module"> block carved
// out and delegated to the TypeScript or JavaScript extractor so the component's
// logic lands in the graph at its real source lines.
type SvelteExtractor struct {
	ts *TypeScriptExtractor
	js *JavaScriptExtractor
}

// NewSvelteExtractor constructs a Svelte component extractor.
func NewSvelteExtractor() *SvelteExtractor {
	return &SvelteExtractor{ts: NewTypeScriptExtractor(), js: NewJavaScriptExtractor()}
}

func (e *SvelteExtractor) Language() string     { return "svelte" }
func (e *SvelteExtractor) Extensions() []string { return []string{".svelte"} }

func (e *SvelteExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	result := &basetypes.ExtractionResult{}
	lineCount := 1 + strings.Count(string(src), "\n")

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: lineCount, Language: "svelte",
	}
	result.Nodes = append(result.Nodes, fileNode)

	componentName := markupComponentName(filePath)
	componentID := filePath + "::" + componentName
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: componentID, Kind: basetypes.KindType, Name: componentName,
		FilePath: filePath, StartLine: 1, EndLine: lineCount, Language: "svelte",
		Meta: map[string]any{"component": true, "exported": true},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: componentID, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: 1,
	})

	carveAndDelegateScripts(src, filePath, fileNode.ID, "svelte", e.ts, e.js, result)
	mineTemplateComponentUsages(src, filePath, componentID, result)
	applyFrameworkTemplatePasses(src, filePath, componentID, "svelte", result)
	return result, nil
}

// markupComponentName derives a component name from a single-file-component path
// (Counter.svelte -> Counter, pages/index.astro -> index). Shared by the
// Svelte/Astro extractors.
func markupComponentName(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
