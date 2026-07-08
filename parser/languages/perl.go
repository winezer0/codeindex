package languages

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// Perl: `sub Name { ... }` for functions, `package Name;` for modules,
// `use Name` / `require Name` for imports. Calls come in many shapes
// (`&name`, `name()`, `Name->method`); we only chase the `name(`
// variety to keep noise down.
var (
	perlSubRe     = regexp.MustCompile(`(?m)^\s*sub\s+(\w+)`)
	perlPackageRe = regexp.MustCompile(`(?m)^\s*package\s+([\w:]+)`)
	perlUseRe     = regexp.MustCompile(`(?m)^\s*(?:use|require)\s+([\w:]+)`)
	perlCallRe    = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\(`)
)

// PerlExtractor extracts Perl source using regex.
type PerlExtractor struct{}

func NewPerlExtractor() *PerlExtractor { return &PerlExtractor{} }

func (e *PerlExtractor) Language() string     { return "perl" }
func (e *PerlExtractor) Extensions() []string { return []string{".pl", ".pm", ".t", ".pod"} }

func (e *PerlExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	lines := strings.Split(string(src), "\n")
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: len(lines),
		Language: "perl",
	}
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)
	add := func(name string, kind basetypes.NodeKind, start, end int) {
		if name == "" || isPerlKeyword(name) {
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
			Language: "perl",
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines,
			FilePath: filePath, Line: start,
		})
	}

	for _, m := range perlPackageRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindType, line, len(lines))
	}
	for _, m := range perlSubRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindFunction, line, findBlockEnd(lines, line))
	}

	for _, m := range perlUseRe.FindAllSubmatchIndex(src, -1) {
		mod := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: "unresolved::import::" + mod,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
		})
	}

	funcRanges := buildFuncRanges(result)
	for _, m := range perlCallRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		if isPerlKeyword(name) {
			continue
		}
		line := lineAt(src, m[0])
		callerID := findEnclosingFunc(funcRanges, line)
		if callerID == "" || strings.HasSuffix(callerID, "::"+name) {
			continue
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID, To: "unresolved::" + name,
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: line,
		})
	}

	return result, nil
}

func isPerlKeyword(s string) bool {
	switch s {
	case "if", "elsif", "else", "unless", "while", "until", "for", "foreach",
		"do", "last", "next", "redo", "return", "my", "our", "local", "state",
		"sub", "package", "use", "no", "require", "defined", "undef", "and",
		"or", "not", "xor", "eq", "ne", "lt", "gt", "le", "ge", "cmp":
		return true
	}
	return false
}

var _ basetypes.Extractor = (*PerlExtractor)(nil)
