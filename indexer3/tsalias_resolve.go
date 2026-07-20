package indexer3

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/resolver3/tsaliasresolve"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

// resolveTypeScriptAliases resolves TypeScript path aliases for all TypeScript/JavaScript files.
// This should be called after the main resolution phase in runPostParsePasses.
func (idx *Indexer3) resolveTypeScriptAliases() {
	if idx.tsalias == nil {
		return
	}

	// Load tsalias collection for this repo
	coll := idx.tsalias.LoadCollection(idx.repoPrefix, idx.rootPath)
	if coll == nil {
		idx.logger.Debug("no tsconfig.json or jsconfig.json found, skipping TypeScript alias resolution")
		return
	}

	idx.logger.Info("resolving TypeScript path aliases",
		zap.String("repoPrefix", idx.repoPrefix))

	// Iterate over all TypeScript/JavaScript files and resolve their imports
	tsExtensions := map[string]bool{
		".ts":  true,
		".tsx": true,
		".js":  true,
		".jsx": true,
		".mjs": true,
		".mts": true,
	}

	var files []string
	for _, node := range idx.graph.AllNodes() {
		if node.Kind == basetypes.KindFile {
			ext := path.Ext(node.FilePath)
			if tsExtensions[ext] {
				files = append(files, node.FilePath)
			}
		}
	}

	if len(files) == 0 {
		idx.logger.Debug("no TypeScript/JavaScript files found")
		return
	}

	var resolvedCount int
	for _, filePath := range files {
		aliasMap, _ := idx.tsalias.FindForFile(filePath, idx.repoPrefix, idx.rootPath)
		if aliasMap == nil {
			continue
		}
		// Resolve all unresolved import edges for this file.
		srcDir := path.Dir(filePath)
		for _, e := range idx.graph.AllEdges() {
			if e.Kind != basetypes.EdgeImports || e.SourceFile != filePath {
				continue
			}
			target := e.To
			if basetypes.IsUnresolvedTarget(target) {
				// Strip UNRS:: prefix to get the raw import path.
				target = strings.TrimPrefix(target, "UNRS::")
				target = strings.TrimPrefix(target, "import::")
				target = strings.TrimPrefix(target, "import:")
			}
			resolved := idx.resolveTSModulePath(target, srcDir, aliasMap)
			if resolved == "" {
				continue
			}
			// Find the target file node.
			targetNode := idx.findFileNode(resolved)
			if targetNode == nil {
				continue
			}
			// Use ReindexEdge to properly update the edge target in graph_memory.
			oldTo := e.To
			e.To = targetNode.ID
			e.Confidence = 0.9
			e.Origin = basetypes.OriginASTResolved
			idx.graph.ReindexEdge(e, oldTo)
			resolvedCount++
		}
	}

	idx.logger.Info("TypeScript alias resolution completed",
		zap.Int("files", len(files)), zap.Int("resolved", resolvedCount))

	idx.logger.Info("TypeScript alias resolution completed",
		zap.Int("files", len(files)), zap.Int("resolved", resolvedCount))
}

// findFileNode finds a file node by its repo-relative path.
// Probes common source file extensions for extensionless alias targets.
func (idx *Indexer3) findFileNode(filePath string) *basetypes.Node {
	// Direct match first.
	for _, n := range idx.graph.AllNodes() {
		if n.Kind == basetypes.KindFile && n.FilePath == filePath {
			return n
		}
	}
	// Extension probe for alias targets (TypeScript allows omitting extensions).
	exts := []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"}
	for _, ext := range exts {
		for _, n := range idx.graph.AllNodes() {
			if n.Kind == basetypes.KindFile && n.FilePath == filePath+ext {
				return n
			}
		}
	}
	return nil
}

// resolveTSModulePath resolves a TypeScript module path using tsalias.
func (idx *Indexer3) resolveTSModulePath(modulePath, srcDir string, aliasMap *tsalias.Map) string {
	if modulePath == "" {
		return ""
	}

	// Relative paths
	if strings.HasPrefix(modulePath, "./") || strings.HasPrefix(modulePath, "../") {
		joined := path.Clean(path.Join(srcDir, modulePath))
		if idx.repoPrefix != "" {
			joined = path.Join(idx.repoPrefix, joined)
		}
		return joined
	}

	// Bare module: try tsalias resolution
	if aliasMap == nil {
		return ""
	}

	repoRel := tsaliasresolve.Resolve(aliasMap, modulePath)
	if repoRel == "" {
		return ""
	}

	nodePath := repoRel
	if idx.repoPrefix != "" {
		nodePath = path.Join(idx.repoPrefix, repoRel)
	}
	return nodePath
}
