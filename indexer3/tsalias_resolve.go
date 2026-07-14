package indexer3

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/resolver3/tsalias"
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

	for _, filePath := range files {
		// Get alias map for this file
		aliasMap, _ := idx.tsalias.FindForFile(filePath, idx.repoPrefix, idx.rootPath)
		if aliasMap == nil {
			continue
		}
	}

	idx.logger.Info("TypeScript alias resolution completed",
		zap.Int("files", len(files)))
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

	repoRel := tsalias.Resolve(aliasMap, modulePath)
	if repoRel == "" {
		return ""
	}

	nodePath := repoRel
	if idx.repoPrefix != "" {
		nodePath = path.Join(idx.repoPrefix, repoRel)
	}
	return nodePath
}

// createRefEdge creates a reference edge from source to target file.
func (idx *Indexer3) createRefEdge(srcPath, tgtPath string, imp importInfo) {
	// Check if target file exists in the graph
	targetExists := false
	for _, node := range idx.graph.AllNodes() {
		if node.FilePath == tgtPath && node.Kind == basetypes.KindFile {
			targetExists = true
			break
		}
	}

	if !targetExists {
		// Target file not indexed yet
		return
	}

	// Create edge
	edge := &basetypes.Edge{
		From:       srcPath,
		To:         tgtPath,
		Kind:       basetypes.EdgeReferences,
		SourceFile: srcPath,
		Line:       imp.Line,
		Meta: map[string]any{
			"modulePath": imp.ModulePath,
			"resolved":   true,
		},
	}

	idx.graph.AddEdge(edge)
}

// importInfo holds information about an import statement.
type importInfo struct {
	ModulePath string
	Line       int
}
