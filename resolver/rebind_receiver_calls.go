package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RebindReceiverCalls reruns receiver-based call binding after graph enrichment passes complete.
func (r *Resolver) RebindReceiverCalls(runCtx context.Context) (int, error) {
	if r == nil || r.graph == nil {
		return 0, nil
	}
	if runCtx == nil {
		return 0, graph_store.ErrNilContext
	}
	ctx, err := r.buildResolverContextInSession(runCtx)
	if err != nil {
		return 0, err
	}
	count := 0
	var batch []graph_store.EdgeReindex
	edges := ctx.edges
	for _, edge := range edges {
		if err := runCtx.Err(); err != nil {
			return count, err
		}
		if edge.Kind != basetypes.EdgeCalls || !shouldResolveReceiverCall(ctx, edge) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, edge)
		if targetName == "" {
			targetName = basetypes.ParseUnifiedNodeID(edge.To).Method
		}
		if targetName == "" {
			continue
		}
		oldKey := basetypes.EdgeKeyOf(edge)
		oldTo := edge.To
		resolved, err := r.resolveReceiverCall(ctx, newResolutionRequest(ctx, edge), targetName)
		if err != nil {
			return count, err
		}
		if !resolved {
			continue
		}
		if edge.To == oldTo {
			if err := r.graph.PersistEdgeAttributesContext(runCtx, edge); err != nil {
				return count, err
			}
			continue
		}
		batch = append(batch, graph_store.NewEdgeReindex(edge, oldKey))
		count++
	}
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count, err
		}
	}
	return count, nil
}
