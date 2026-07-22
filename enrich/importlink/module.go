// Package importlink deterministically links import paths to file or module nodes.
package importlink

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveModuleLinks resolves canonical external import targets to concrete module nodes
// created during Phase 0 (manifest scanning).
// Returns the number of edges resolved.
func ResolveModuleLinks(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	count := 0
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeImports || !basetypes.IsExternalSource(e.Source) {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		if mod := findModuleByPath(g, importPath); mod != nil {
			e.To = mod.ID
			count++
		}
	}
	return count
}

func findModuleByPath(g graph_store.Store, importPath string) *basetypes.Node {
	var best *basetypes.Node
	bestLen := 0
	for _, n := range g.AllNodes() {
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
			return n
		}
		if strings.HasPrefix(importPath, name+"/") && len(name) > bestLen {
			best = n
			bestLen = len(name)
		}
	}
	return best
}

func modulePathFromID(id string) string {
	return parseModulePath(id)
}
