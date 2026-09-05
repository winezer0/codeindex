// Package tsaliaslink consumes TypeScript path alias context and rewrites import edges.
package tsaliaslink

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"strings"

	"github.com/winezer0/codeindex/enrich/importlink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
)

// Input represents the graph and context required for TypeScript path alias linking.
type Input struct {
	Context    context.Context
	Graph      graph_store.ContextGraphWriter
	Cache      *tsalias.Cache
	RepoPrefix string
	RootPath   string
	Logger     *slog.Logger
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
		logger = logging.Nop()
	}
	// Load tsalias collection for this repo
	coll := input.Cache.LoadCollection(input.RepoPrefix, input.RootPath)
	if coll == nil {
		logger.Debug("no tsconfig.json or jsconfig.json found, skipping TypeScript alias resolution")
		return 0, nil
	}
	logger.Info("resolving TypeScript path aliases",
		slog.String("repoPrefix", input.RepoPrefix))
	// Iterate over all TypeScript/JavaScript files and resolve their imports
	tsExtensions := map[string]bool{
		".ts":  true,
		".tsx": true,
		".js":  true,
		".jsx": true,
		".mjs": true,
		".mts": true,
	}
	type rewrite struct {
		edge   *basetypes.Edge
		target string
	}
	var rewrites []rewrite
	fileCount := 0
	var err error
	read := func(reader graph_store.ContextReader) error {
		allNodes, err := graph_store.ReadAllNodesStrict(ctx, reader)
		if err != nil {
			return err
		}
		allEdges, err := graph_store.ReadAllEdgesStrict(ctx, reader)
		if err != nil {
			return err
		}
		var files []string
		for _, node := range allNodes {
			if node == nil || node.Kind != basetypes.KindFile {
				continue
			}
			if tsExtensions[path.Ext(node.FilePath)] {
				files = append(files, node.FilePath)
			}
		}
		for _, filePath := range files {
			aliasMap, _ := input.Cache.FindForFile(filePath, input.RepoPrefix, input.RootPath)
			if aliasMap == nil {
				continue
			}
			srcDir := path.Dir(filePath)
			for _, e := range allEdges {
				if e == nil || e.Kind != basetypes.EdgeImports || e.SourceFile != filePath {
					continue
				}
				target := e.To
				if repoutils.IsUnresolvedTarget(target) {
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
				targetNode := findFileNodeInNodes(allNodes, resolved)
				if targetNode != nil {
					rewrites = append(rewrites, rewrite{edge: e, target: targetNode.ID})
				}
			}
		}
		fileCount = len(files)
		return nil
	}
	if provider, ok := input.Graph.(graph_store.ContextReadSessionProvider); ok {
		err = provider.WithContextReadSession(ctx, read)
	} else {
		err = read(input.Graph)
	}
	if err != nil {
		return 0, err
	}
	var resolvedCount int
	for _, item := range rewrites {
		if item.edge.To == item.target {
			continue
		}
		item.edge.Origin = basetypes.OriginASTResolved
		changed, err := graph_store.RewriteEdgeTarget(ctx, input.Graph, item.edge, item.target)
		if err != nil {
			return resolvedCount, err
		}
		if changed {
			resolvedCount++
		}
	}
	if len(rewrites) == 0 {
		logger.Debug("no TypeScript/JavaScript imports require alias resolution")
	}
	logger.Info("TypeScript alias resolution completed",
		slog.Int("files", fileCount), slog.Int("resolved", resolvedCount))
	return resolvedCount, nil
}

// findFileNode finds a file node by its repo-relative path.
// Probes common source file extensions for extensionless alias targets.
func findFileNode(ctx context.Context, g graph_store.ContextReader, filePath string) (*basetypes.Node, error) {
	allNodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return nil, err
	}
	return findFileNodeInNodes(allNodes, filePath), nil
}
func findFileNodeInNodes(allNodes []*basetypes.Node, filePath string) *basetypes.Node {
	// Direct match first.
	for _, n := range allNodes {
		if n == nil {
			continue
		}
		if n.Kind == basetypes.KindFile && n.FilePath == filePath {
			return n
		}
	}
	// Extension probe for alias targets (TypeScript allows omitting extensions).
	exts := []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"}
	for _, ext := range exts {
		for _, n := range allNodes {
			if n == nil {
				continue
			}
			if n.Kind == basetypes.KindFile && n.FilePath == filePath+ext {
				return n
			}
		}
	}
	return nil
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
