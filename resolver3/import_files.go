package resolver3

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

var importProbeExts = []string{"", ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".php", ".kt", ".java", ".cs", ".c", ".h", ".cpp", ".hpp", ".rs"}

func (ctx *ResolverContext) findImportFile(e *basetypes.Edge, importPath string) *basetypes.Node {
	for _, candidate := range importPathCandidates(e, importPath) {
		if file := ctx.findFileByPathCandidate(candidate); file != nil {
			return file
		}
	}
	return nil
}

func importPathCandidates(e *basetypes.Edge, importPath string) []string {
	base := normalizeImportPath(importPath)
	out := []string{base}
	if strings.Contains(base, ".") && !strings.Contains(base, "/") {
		out = append(out, strings.ReplaceAll(base, ".", "/"))
	}
	if strings.HasPrefix(base, "./") || strings.HasPrefix(base, "../") {
		if sourceDir := importSourceDir(e); sourceDir != "" {
			out = append(out, filepath.ToSlash(filepath.Clean(filepath.Join(sourceDir, base))))
		}
	}
	return uniqueStrings(out)
}

func normalizeImportPath(importPath string) string {
	importPath = strings.TrimSpace(importPath)
	importPath = strings.Trim(importPath, "\"'")
	return filepath.ToSlash(importPath)
}

func importSourceDir(e *basetypes.Edge) string {
	if e == nil || e.SourceFile == "" {
		return ""
	}
	dir := filepath.ToSlash(filepath.Dir(e.SourceFile))
	if dir == "." {
		return ""
	}
	return dir
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func (ctx *ResolverContext) findFileByPathCandidate(candidate string) *basetypes.Node {
	candidate = filepath.ToSlash(candidate)
	for _, ext := range importProbeExts {
		probe := candidate
		if ext != "" && filepath.Ext(probe) == "" {
			probe += ext
		}
		if file := ctx.exactFilePath(probe); file != nil {
			return file
		}
	}
	return nil
}

func (ctx *ResolverContext) exactFilePath(path string) *basetypes.Node {
	path = filepath.ToSlash(path)
	for _, n := range ctx.nodeByID {
		if n == nil || n.Kind != basetypes.KindFile {
			continue
		}
		filePath := filepath.ToSlash(n.FilePath)
		if filePath == path || strings.EqualFold(filePath, path) {
			return n
		}
	}
	return nil
}

func (r *Resolver) resolveExternalImport(e *basetypes.Edge, importPath string) bool {
	source := externalImportSource(e, importPath)
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       basetypes.ShortModuleName(importPath),
		PkgName:    importPath,
		Language:   edgeLanguage(e),
		ImportType: "package",
		IsResolved: true,
	}
	if toNode.Name == "" {
		toNode.Name = importPath
	}
	nodeID := toNode.ToNodeID()
	if r.graph.GetNode(nodeID) == nil {
		r.graph.AddNode(&basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindModule,
			Name:     toNode.Name,
			PkgName:  importPath,
			Language: toNode.Language,
			Meta:     syntheticNodeMeta(source, nil),
		})
	}
	e.To = nodeID
	e.Source = source
	e.Confidence = 0.7
	e.Origin = basetypes.OriginASTInferred
	return true
}

func externalImportSource(e *basetypes.Edge, importPath string) string {
	if stdlib.IsStdLib(edgeLanguage(e), importPath) {
		return basetypes.SourceStd
	}
	source := basetypes.NormalizeImportSource(e.Source)
	if basetypes.IsExternalSource(source) {
		return source
	}
	if source == basetypes.SourceImport {
		return basetypes.SourceDep
	}
	return basetypes.SourceUnknown
}
