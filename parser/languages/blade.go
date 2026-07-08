package languages

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// Blade is Laravel's templating engine. Directives start with `@` and
// their arguments are parenthesised string literals. The extractor
// models `@section`, `@yield`, `@component`, `@include` as function
// nodes, and `@extends` as an import edge so cross-template inheritance
// shows up in the graph.
var (
	bladeSectionRe   = regexp.MustCompile(`(?m)@section\s*\(\s*['"]([^'"]+)['"]`)
	bladeYieldRe     = regexp.MustCompile(`(?m)@yield\s*\(\s*['"]([^'"]+)['"]`)
	bladeComponentRe = regexp.MustCompile(`(?m)@component\s*\(\s*['"]([^'"]+)['"]`)
	bladeIncludeRe   = regexp.MustCompile(`(?m)@include\s*\(\s*['"]([^'"]+)['"]`)
	bladeExtendsRe   = regexp.MustCompile(`(?m)@extends\s*\(\s*['"]([^'"]+)['"]`)
)

// BladeExtractor extracts Laravel Blade templates using regex.
type BladeExtractor struct{}

func NewBladeExtractor() *BladeExtractor { return &BladeExtractor{} }

func (e *BladeExtractor) Language() string     { return "blade" }
func (e *BladeExtractor) Extensions() []string { return []string{".blade", ".blade.php"} }

func (e *BladeExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	lines := strings.Split(string(src), "\n")
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: len(lines),
		Language: "blade",
	}
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)
	add := func(name string, kind basetypes.NodeKind, start, end int) {
		if name == "" {
			return
		}
		id := filePath + "::" + name
		if seen[id] {
			return
		}
		seen[id] = true
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: kind, Name: name,
			FilePath: filePath, StartLine: start, EndLine: end,
			Language: "blade",
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines,
			FilePath: filePath, Line: start,
		})
	}

	for _, re := range []*regexp.Regexp{bladeSectionRe, bladeYieldRe, bladeComponentRe, bladeIncludeRe} {
		for _, m := range re.FindAllSubmatchIndex(src, -1) {
			name := string(src[m[2]:m[3]])
			line := lineAt(src, m[0])
			add(name, basetypes.KindFunction, line, line)
		}
	}

	for _, m := range bladeExtendsRe.FindAllSubmatchIndex(src, -1) {
		mod := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: "unresolved::import::" + mod,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
		})
	}

	return result, nil
}

var _ basetypes.Extractor = (*BladeExtractor)(nil)
