// Package importlink deterministically links import paths to file or module nodes.
package importlink

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveModuleLinks resolves canonical external import targets to concrete module nodes
// created during Phase 0 (manifest scanning).
// Returns the number of edges resolved.
func ResolveModuleLinks(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	edges, err := g.AllEdgesContext(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, e := range edges {
		if e.Kind != basetypes.EdgeImports || !basetypes.IsExternalSource(e.Source) {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		mod, err := findModuleByPath(ctx, g, importPath)
		if err != nil {
			return count, err
		}
		if mod != nil {
			e.To = mod.ID
			count++
		}
	}
	return count, nil
}

func findModuleByPath(ctx context.Context, g graph_store.Store, importPath string) (*basetypes.Node, error) {
	nodes, err := g.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	var best *basetypes.Node
	bestLen := 0
	for _, n := range nodes {
		if n == nil || n.Kind != basetypes.KindModule {
			continue
		}
		name := n.Name
		if name == "" {
			name = modulePathFromID(n.ID)
		}
		if name == "" {
			continue
		}
		if importPath == name {
			return n, nil
		}
		if strings.HasPrefix(importPath, name+"/") && len(name) > bestLen {
			best = n
			bestLen = len(name)
		}
	}
	return best, nil
}

func modulePathFromID(id string) string {
	return parseModulePath(id)
}
