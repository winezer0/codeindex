package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// lookupStdlibReceiverMethod resolves a receiver method through shared language metadata.
func lookupStdlibReceiverMethod(edge *basetypes.Edge, receiverType, methodName string) (stdlib.Method, bool) {
	if edge == nil || edgeLanguage(edge) == "" {
		return stdlib.Method{}, false
	}
	importPath := exactImportPath(edge)
	if importPath == "" {
		return stdlib.Method{}, false
	}
	return stdlib.LookupReceiverMethod(edgeLanguage(edge), importPath, receiverType, methodName)
}

// exactImportPath extracts the exact package path carried by parser/import binding metadata.
func exactImportPath(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	if edge.Meta != nil {
		if path, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && strings.TrimSpace(path) != "" {
			return strings.TrimSpace(path)
		}
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	return strings.TrimSpace(target.PkgName)
}

// queueResolverRetarget applies a canonical target and defers one atomic index update for the resolver batch.
func queueResolverRetarget(ctx *ResolverContext, edge *basetypes.Edge, newTo string) bool {
	if ctx == nil || edge == nil {
		return false
	}
	reindex, changed := graph_store.RetargetEdge(edge, newTo)
	if !changed {
		return false
	}
	ctx.pendingReindexes = append(ctx.pendingReindexes, reindex)
	if ctx.retargetedEdges == nil {
		ctx.retargetedEdges = make(map[*basetypes.Edge]struct{})
	}
	ctx.retargetedEdges[edge] = struct{}{}
	return true
}
