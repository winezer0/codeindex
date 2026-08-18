// Package tsaliaslink consumes TypeScript path alias context and rewrites import edges.
package tsaliaslink

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/winezer0/codeindex/enrich/importlink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

// Input represents the graph and context required for TypeScript path alias linking.
type Input struct {
	Context    context.Context
	Graph      graph_store.Store
	Cache      *tsalias.Cache
	RepoPrefix string
	RootPath   string
	Logger     *zap.Logger
}

// Resolve rewrites import edges using TypeScript path alias context.
func Resolve(input Input) (int, error) {
	if input.Graph == nil || input.Cache == nil {
		return 0, nil
	}
	ctx := input.Context
	if ctx == nil {
		return 0, errors.New("tsaliaslink: nil context")
	}
	logger := input.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	// Load tsalias collection for this repo
	coll := input.Cache.LoadCollection(input.RepoPrefix, input.RootPath)
	if coll == nil {
		logger.Debug("no tsconfig.json or jsconfig.json found, skipping TypeScript alias resolution")
		return 0, nil
	}

	logger.Info("resolving TypeScript path aliases",
		zap.String("repoPrefix", input.RepoPrefix))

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
	allNodes, err := input.Graph.AllNodesContext(ctx)
	if err != nil {
		return 0, err
	}
	for _, node := range allNodes {
		if node.Kind == basetypes.KindFile {
			ext := path.Ext(node.FilePath)
			if tsExtensions[ext] {
				files = append(files, node.FilePath)
			}
		}
	}

	if len(files) == 0 {
		logger.Debug("no TypeScript/JavaScript files found")
		return 0, nil
	}

	var resolvedCount int
	for _, filePath := range files {
		aliasMap, _ := input.Cache.FindForFile(filePath, input.RepoPrefix, input.RootPath)
		if aliasMap == nil {
			continue
		}
		// Resolve all unresolved import edges for this file.
		srcDir := path.Dir(filePath)
		allEdges, err := input.Graph.AllEdgesContext(ctx)
		if err != nil {
			return resolvedCount, err
		}
		for _, e := range allEdges {
			if e.Kind != basetypes.EdgeImports || e.SourceFile != filePath {
				continue
			}
			target := e.To
			if basetypes.IsUnresolvedTarget(target) {
				var ok bool
				target, ok = importlink.ParseImportTarget(target)
				if !ok {
					continue
				}
			}
			resolved := resolveTSModulePath(target, srcDir, aliasMap, input.RepoPrefix)
			if resolved == "" {
				continue
			}
			// Find the target file node.
			targetNode, err := findFileNode(ctx, input.Graph, resolved)
			if err != nil {
				return resolvedCount, err
			}
			if targetNode == nil {
				continue
			}
			// Use ReindexEdge to properly update the edge target in graph_memory.
			changed, err := graph_store.RewriteEdgeTarget(ctx, input.Graph, e, targetNode.ID)
			if err != nil {
				return resolvedCount, err
			}
			if !changed {
				continue
			}
			e.Confidence = 0.9
			e.Origin = basetypes.OriginASTResolved
			resolvedCount++
		}
	}

	logger.Info("TypeScript alias resolution completed",
		zap.Int("files", len(files)), zap.Int("resolved", resolvedCount))
	return resolvedCount, nil
}

// findFileNode finds a file node by its repo-relative path.
// Probes common source file extensions for extensionless alias targets.

func findFileNode(ctx context.Context, g graph_store.Store, filePath string) (*basetypes.Node, error) {
	allNodes, err := g.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	// Direct match first.
	for _, n := range allNodes {
		if n.Kind == basetypes.KindFile && n.FilePath == filePath {
			return n, nil
		}
	}
	// Extension probe for alias targets (TypeScript allows omitting extensions).
	exts := []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"}
	for _, ext := range exts {
		for _, n := range allNodes {
			if n.Kind == basetypes.KindFile && n.FilePath == filePath+ext {
				return n, nil
			}
		}
	}
	return nil, nil
}

// resolveTSModulePath resolves a TypeScript module path using tsalias.
func resolveTSModulePath(modulePath, srcDir string, aliasMap *tsalias.Map, repoPrefix string) string {
	if modulePath == "" {
		return ""
	}

	// Relative paths
	if strings.HasPrefix(modulePath, "./") || strings.HasPrefix(modulePath, "../") {
		joined := path.Clean(path.Join(srcDir, modulePath))
		if repoPrefix != "" {
			joined = path.Join(repoPrefix, joined)
		}
		return joined
	}

	// Bare module: try tsalias resolution
	if aliasMap == nil {
		return ""
	}

	repoRel := resolveAliasPath(aliasMap, modulePath)
	if repoRel == "" {
		return ""
	}

	nodePath := repoRel
	if repoPrefix != "" {
		nodePath = path.Join(repoPrefix, repoRel)
	}
	return nodePath
}
