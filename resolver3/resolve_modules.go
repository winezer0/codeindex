package resolver3

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (r *Resolver) resolveModuleLinks(ctx *ResolverContext) int {
	count := 0
	var batch []graph_store.EdgeReindex
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		oldTo := e.To
		if mod := findModuleNode(ctx, importPath); mod != nil {
			e.To = mod.ID
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}
	if len(batch) > 0 {
		r.graph.ReindexEdges(batch)
	}
	return count
}

func findModuleNode(ctx *ResolverContext, importPath string) *basetypes.Node {
	var best *basetypes.Node
	bestLen := 0
	for _, n := range ctx.nodeByID {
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
