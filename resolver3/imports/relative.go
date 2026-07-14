package imports

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveRelativeImports resolves relative import paths (./foo, ../bar) to file nodes.
func ResolveRelativeImports(g graph_store.Store) int {
	count := 0
	for _, e := range g.GetRepoEdges("") {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::") {
			continue
		}
		relPath := strings.TrimPrefix(to, "import::")
		if !strings.HasPrefix(relPath, "./") && !strings.HasPrefix(relPath, "../") {
			continue
		}
		// Resolve relative to caller's directory
		caller := g.GetNode(e.From)
		if caller == nil || caller.FilePath == "" {
			continue
		}
		dir := filepath.Dir(caller.FilePath)
		resolved := filepath.Join(dir, relPath)
		resolved = filepath.ToSlash(resolved)

		// Find file node matching resolved path
		for _, n := range g.GetRepoNodes("") {
			if n != nil && n.Kind == basetypes.KindFile {
				if n.FilePath == resolved || n.ID == resolved {
					e.To = n.ID
					count++
					break
				}
			}
		}
	}
	return count
}

// ResolveNPMImports resolves npm package imports to module nodes.
func ResolveNPMImports(g graph_store.Store) int {
	count := 0
	for _, e := range g.GetRepoEdges("") {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::") {
			continue
		}
		pkgPath := strings.TrimPrefix(to, "import::")
		// Skip relative and absolute imports
		if strings.HasPrefix(pkgPath, ".") || strings.HasPrefix(pkgPath, "/") {
			continue
		}
		// Find module node by package name
		moduleID := "module::" + pkgPath
		if g.GetNode(moduleID) != nil {
			e.To = moduleID
			count++
		}
	}
	return count
}

// ResolveWorkspaceImports resolves workspace: protocol imports (Rust).
func ResolveWorkspaceImports(g graph_store.Store) int {
	count := 0
	for _, e := range g.GetRepoEdges("") {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::workspace:") {
			continue
		}
		name := strings.TrimPrefix(to, "import::workspace:")
		// Find local workspace member package
		for _, n := range g.GetRepoNodes("") {
			if n != nil && n.Kind == basetypes.KindModule && n.Name == name {
				e.To = n.ID
				count++
				break
			}
		}
	}
	return count
}
