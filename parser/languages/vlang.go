package languages

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// V is a Go-like language with `fn`, `struct`, `interface`, and
// `enum`. Imports use `import x`, `import x.y`, or `import x as y`.
var (
	vlangFuncRe   = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?fn\s+(?:\([^)]*\)\s+)?(\w+)\s*\(`)
	vlangStructRe = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?struct\s+(\w+)\b`)
	vlangIfaceRe  = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?interface\s+(\w+)\b`)
	vlangEnumRe   = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?enum\s+(\w+)\b`)
	vlangTypeRe   = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?type\s+(\w+)\s*=`)
	vlangImportRe = regexp.MustCompile(`(?m)^\s*import\s+([\w.]+)`)
	vlangModuleRe = regexp.MustCompile(`(?m)^\s*module\s+(\w+)`)
	vlangCallRe   = regexp.MustCompile(`\b([a-zA-Z_]\w*)\s*\(`)
)

// VlangExtractor extracts V source using regex.
type VlangExtractor struct{}

func NewVlangExtractor() *VlangExtractor { return &VlangExtractor{} }

func (e *VlangExtractor) Language() string     { return "v" }
func (e *VlangExtractor) Extensions() []string { return []string{".v", ".vsh"} }

func (e *VlangExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	lines := strings.Split(string(src), "\n")
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: len(lines),
		Language: "v",
	}
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)
	add := func(name string, kind basetypes.NodeKind, start, end int) {
		if name == "" || isVlangKeyword(name) {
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
			Language: "v",
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines,
			FilePath: filePath, Line: start,
		})
	}

	for _, m := range vlangModuleRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindType, line, line)
	}
	for _, m := range vlangFuncRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindFunction, line, findBlockEnd(lines, line))
	}
	for _, m := range vlangStructRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindType, line, findBlockEnd(lines, line))
	}
	for _, m := range vlangIfaceRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindType, line, findBlockEnd(lines, line))
	}
	for _, m := range vlangEnumRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindType, line, findBlockEnd(lines, line))
	}
	for _, m := range vlangTypeRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		add(name, basetypes.KindType, line, line)
	}

	for _, m := range vlangImportRe.FindAllSubmatchIndex(src, -1) {
		mod := string(src[m[2]:m[3]])
		line := lineAt(src, m[0])
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileNode.ID, To: "unresolved::import::" + mod,
			Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
		})
	}

	funcRanges := buildFuncRanges(result)
	for _, m := range vlangCallRe.FindAllSubmatchIndex(src, -1) {
		name := string(src[m[2]:m[3]])
		if isVlangKeyword(name) {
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

func isVlangKeyword(s string) bool {
	switch s {
	case "if", "else", "for", "match", "in", "is", "or", "and",
		"return", "defer", "go", "spawn", "break", "continue",
		"fn", "struct", "interface", "enum", "type", "const",
		"module", "import", "pub", "mut", "shared", "static",
		"true", "false", "none", "as", "unsafe", "asm", "lock", "rlock":
		return true
	}
	return false
}

var _ basetypes.Extractor = (*VlangExtractor)(nil)
