package importlink

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

var importProbeExts = []string{"", ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".php", ".kt", ".java", ".cs", ".c", ".h", ".cpp", ".hpp", ".rs"}

// ResolveFileImports deterministically links import paths to existing file nodes.
func ResolveFileImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		importPath, ok := parseImportTarget(edgeTarget(e))
		if !ok {
			continue
		}
		if file := findImportFile(g, e, importPath); file != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = file.ID
			e.Confidence = 0.92
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}

// ResolveExternalImports deterministically materializes still-unlinked external imports as module nodes.
func ResolveExternalImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		importPath, ok := parseImportTarget(edgeTarget(e))
		if !ok {
			continue
		}
		oldTo := e.To
		nodeID := ensureExternalModule(g, e, importPath)
		e.To = nodeID
		e.Source = externalImportSource(e, importPath)
		e.Confidence = 0.7
		e.Origin = basetypes.OriginASTInferred
		batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
		resolved++
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}

func edgeTarget(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	return e.To
}

func findImportFile(g graph_store.Store, e *basetypes.Edge, importPath string) *basetypes.Node {
	for _, candidate := range importPathCandidates(e, importPath) {
		if file := findFileByPathCandidate(g, candidate); file != nil {
			return file
		}
	}
	if candidates := findFilesInImportDir(g, importPath); len(candidates) == 1 {
		return candidates[0]
	}
	if last := lastPathComp(importPath); last != "" {
		candidates := findFilesByLastDirComp(g, last)
		if len(candidates) == 1 {
			return candidates[0]
		}
	}
	return nil
}

func importPathCandidates(e *basetypes.Edge, importPath string) []string {
	base := normalizeImportPath(importPath)
	var out []string
	if basetypes.NormalizeImportSource(e.Source) == basetypes.SourceLocal {
		sourceDir := importSourceDir(e)
		out = append(out, filepath.ToSlash(filepath.Clean(filepath.Join(sourceDir, base))))
	}
	out = append(out, base)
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

func findFileByPathCandidate(g graph_store.Store, candidate string) *basetypes.Node {
	candidate = filepath.ToSlash(candidate)
	for _, ext := range importProbeExts {
		probe := candidate
		if ext != "" && filepath.Ext(probe) == "" {
			probe += ext
		}
		if file := exactFilePath(g, probe); file != nil {
			return file
		}
	}
	return nil
}

func exactFilePath(g graph_store.Store, path string) *basetypes.Node {
	path = filepath.ToSlash(path)
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil {
			continue
		}
		filePath := filepath.ToSlash(n.FilePath)
		if filePath == path || strings.EqualFold(filePath, path) {
			return n
		}
	}
	return nil
}

func findFilesInImportDir(g graph_store.Store, importPath string) []*basetypes.Node {
	dir := filepath.ToSlash(importPath)
	prefix := dir + "/"
	var candidates []*basetypes.Node
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil || n.FilePath == "" {
			continue
		}
		filePath := filepath.ToSlash(n.FilePath)
		if filePath == dir || strings.HasPrefix(filePath, prefix) {
			candidates = append(candidates, n)
		}
	}
	return candidates
}

func findFilesByLastDirComp(g graph_store.Store, last string) []*basetypes.Node {
	var candidates []*basetypes.Node
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil || n.FilePath == "" {
			continue
		}
		if lastPathComp(filepath.Dir(filepath.ToSlash(n.FilePath))) == last {
			candidates = append(candidates, n)
		}
	}
	return candidates
}

func lastPathComp(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func ensureExternalModule(g graph_store.Store, e *basetypes.Edge, importPath string) string {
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
	if g.GetNode(nodeID) == nil {
		source := externalImportSource(e, importPath)
		g.AddNode(&basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindModule,
			Name:     toNode.Name,
			PkgName:  importPath,
			Language: toNode.Language,
			Source:   source,
			Meta: map[string]any{
				basetypes.MetaSynthetic: true,
				basetypes.MetaSource:    source,
			},
		})
	}
	return nodeID
}

func externalImportSource(e *basetypes.Edge, importPath string) string {
	if stdlib.IsStdLib(edgeLanguage(e), importPath) {
		return basetypes.SourceStd
	}
	source := basetypes.NormalizeImportSource(e.Source)
	if basetypes.IsExternalSource(source) {
		return source
	}
	if source == basetypes.SourceLocal {
		return source
	}
	if source == basetypes.SourceImport {
		return basetypes.SourceDep
	}
	return basetypes.SourceUnknown
}

func edgeLanguage(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	tn := basetypes.ParseUnifiedNodeID(e.To)
	if tn.Language != "" {
		return tn.Language
	}
	return ""
}
