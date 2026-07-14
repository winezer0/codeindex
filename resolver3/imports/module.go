// Package imports resolves import paths to module nodes.
package imports

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveModuleLinks resolves ext::import::* edges to concrete module nodes
// created during Phase 0 (manifest scanning).
// Returns the number of edges resolved.
func ResolveModuleLinks(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	count := 0
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		importPath := strings.TrimPrefix(e.To, "ext::import::")
		if importPath == e.To {
			continue
		}
		if mod := findModuleByPath(g, importPath); mod != nil {
			e.To = mod.ID
			count++
		}
	}
	return count
}

// findModuleByPath finds a module node that covers the given import path.
// Matches exact path or prefix (e.g. module "github.com/foo/bar" covers
// import "github.com/foo/bar/v2").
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

// modulePathFromID extracts the path from a module node ID.
// ID format: "module::<ecosystem>::<path>" or "module::<path>".
func modulePathFromID(id string) string {
	if idx := strings.Index(id, "module::"); idx >= 0 {
		rest := id[idx+8:]
		// Strip ecosystem prefix if present (e.g. "go::github.com/foo")
		if parts := strings.SplitN(rest, "::", 2); len(parts) == 2 {
			return parts[1]
		}
		return rest
	}
	return ""
}
