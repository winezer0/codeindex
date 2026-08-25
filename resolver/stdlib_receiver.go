package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ensureResolverNode persists a materialized target before deferred edge
// reindexes are flushed and exposes it to the current resolver context.
func ensureResolverNode(ctx *ResolverContext, graph graph_store.ContextGraphWriter, node *basetypes.Node) error {
	if ctx == nil || ctx.context == nil || graph == nil || node == nil {
		return graph_store.ErrNilContext
	}
	existing, err := graph_store.ReadNodeStrict(ctx.context, graph, node.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		if err := graph.AddNodeContext(ctx.context, node); err != nil {
			return err
		}
		existing = node
	}
	ctx.nodeByID[existing.ID] = existing
	return nil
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
	if basetypes.IsResolvedTarget(newTo) {
		if edge.Origin == basetypes.OriginASTInferredFallback {
			edge.Origin = basetypes.OriginASTInferred
		}
		if basetypes.OriginScore(edge.Origin) > basetypes.OriginScore(basetypes.OriginTextMatched) && edge.Meta != nil {
			delete(edge.Meta, basetypes.MetaSpeculative)
		}
	}
	ctx.pendingReindexes = append(ctx.pendingReindexes, reindex)
	if ctx.retargetedEdges == nil {
		ctx.retargetedEdges = make(map[*basetypes.Edge]struct{})
	}
	ctx.retargetedEdges[edge] = struct{}{}
	return true
}
