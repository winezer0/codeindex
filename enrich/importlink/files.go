package importlink

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

var importProbeExts = []string{"", ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".php", ".kt", ".java", ".cs", ".c", ".h", ".cpp", ".hpp", ".rs"}

// ResolveFileImports deterministically links import paths to existing file nodes.
func ResolveFileImports(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	resolved := 0
	files, err := buildFileIndex(ctx, g)
	if err != nil {
		return 0, err
	}
	var batch []graph_store.EdgeReindex
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	for _, e := range edges {
		importPath, ok := parseImportTarget(edgeTarget(e))
		if !ok {
			continue
		}
		if file := findImportFile(files, e, importPath); file != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = file.ID
			e.Confidence = 0.92
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

// ResolveExternalImports deterministically materializes still-unlinked external imports as module nodes.
func ResolveExternalImports(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	for _, e := range edges {
		importPath, ok := parseImportTarget(edgeTarget(e))
		if !ok {
			continue
		}
		oldTo := e.To
		if isLocalLookingImport(e, importPath) {
			markLocalMiss(e)
		} else {
			e.Source = externalImportSource(e, importPath)
			e.Confidence = 0.7
		}
		nodeID, err := ensureExternalModule(ctx, g, e, importPath)
		if err != nil {
			return resolved, err
		}
		e.To = nodeID
		e.Origin = basetypes.OriginASTInferred
		batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
		resolved++
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

func edgeTarget(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	return e.To
}

func findImportFile(idx *fileIndex, e *basetypes.Edge, importPath string) *basetypes.Node {
	for _, candidate := range importPathCandidates(e, importPath) {
		if file := idx.exact(candidate); file != nil {
			return file
		}
	}
	matchPath := structuredImportPath(e, importPath)
	if candidates := idx.inDir(matchPath); len(candidates) == 1 {
		return candidates[0]
	}
	if last := lastPathComp(matchPath); last != "" {
		if file, candidates := idx.uniqueByName(last); file != nil {
			return file
		} else {
			annotateImportCandidates(e, candidates, "file_name")
		}
		candidates := idx.inLastDir(last)
		if len(candidates) == 1 {
			return candidates[0]
		}
	}
	return nil
}

func importPathCandidates(e *basetypes.Edge, importPath string) []string {
	base := normalizeImportPath(importPath)
	var out []string
	if structured := structuredImportPath(e, base); structured != base {
		out = append(out, structured)
	}
	out = append(out, languagePathCandidates(e, base)...)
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

func structuredImportPath(edge *basetypes.Edge, fallback string) string {
	if edge == nil || edge.Meta == nil {
		return fallback
	}
	path, _ := edge.Meta[basetypes.MetaImportPath].(string)
	if path == "" {
		return fallback
	}
	return normalizeImportPath(path)
}

func languagePathCandidates(e *basetypes.Edge, path string) []string {
	sourceDir := importSourceDir(e)
	if strings.Contains(path, "__DIR__") {
		path = strings.ReplaceAll(path, "__DIR__", sourceDir)
		path = strings.NewReplacer(" . ", "", "'", "", "\"", "").Replace(path)
		return []string{path}
	}
	if strings.HasPrefix(path, "crate::") {
		return rustPathCandidates("", strings.TrimPrefix(path, "crate::"))
	}
	if strings.HasPrefix(path, "self::") {
		return rustPathCandidates(sourceDir, strings.TrimPrefix(path, "self::"))
	}
	if strings.HasPrefix(path, "super::") {
		return rustPathCandidates(sourceDir, strings.TrimPrefix(path, "super::"))
	}
	return nil
}

func rustPathCandidates(baseDir, path string) []string {
	parts := strings.Split(strings.ReplaceAll(path, "::", "/"), "/")
	var out []string
	for end := len(parts); end > 0; end-- {
		allParts := append([]string{baseDir}, parts[:end]...)
		modulePath := filepath.ToSlash(filepath.Join(allParts...))
		out = append(out, modulePath+".rs", modulePath+"/mod.rs")
	}
	return out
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

func lastPathComp(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func isLocalLookingImport(e *basetypes.Edge, importPath string) bool {
	if e == nil {
		return false
	}
	if basetypes.IsLocalRepoSource(basetypes.NormalizeImportSource(e.Source)) {
		return true
	}
	return strings.HasPrefix(importPath, "./") || strings.HasPrefix(importPath, "../") ||
		strings.Contains(importPath, "__DIR__") || strings.HasPrefix(importPath, "crate::") ||
		strings.HasPrefix(importPath, "self::") || strings.HasPrefix(importPath, "super::")
}

func markLocalMiss(e *basetypes.Edge) {
	e.Source = basetypes.SourceMiss
	e.Confidence = 0.4
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	e.Meta[basetypes.MetaSpeculative] = true
	e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonLocalMiss
}

func ensureExternalModule(ctx context.Context, g graph_store.Store, e *basetypes.Edge, importPath string) (string, error) {
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       basetypes.ShortModuleName(importPath),
		PkgName:    importPath,
		Language:   edgeLanguage(e),
		ImportType: basetypes.ImportTypePackage,
		IsResolved: true,
	}
	if toNode.Name == "" {
		toNode.Name = importPath
	}
	nodeID := toNode.ToNodeID()
	node, err := g.GetNodeContext(ctx, nodeID)
	if err != nil {
		return "", err
	}
	if node == nil {
		source := externalImportSource(e, importPath)
		if err := g.AddNodeContext(ctx, &basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindModule,
			Name:     toNode.Name,
			PkgName:  importPath,
			Language: toNode.Language,
			Source:   source,
			Meta:     externalModuleMeta(source),
		}); err != nil {
			return "", err
		}
	}
	return nodeID, nil
}

func externalModuleMeta(source string) map[string]any {
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
		basetypes.MetaSource:    source,
	}
	if source == basetypes.SourceMiss {
		meta[basetypes.MetaSpeculative] = true
		meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonLocalMiss
	}
	return meta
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
