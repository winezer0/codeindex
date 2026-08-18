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
	ctx, err := buildResolverContext(runCtx, r.graph)
	if err != nil {
		return 0, err
	}
	count := 0
	var batch []graph_store.EdgeReindex
	edges, err := graph_store.ReadAllEdgesStrict(runCtx, r.graph)
	if err != nil {
		return 0, err
	}
	for _, edge := range edges {
		if err := runCtx.Err(); err != nil {
			return count, err
		}
		if edge.Kind != basetypes.EdgeCalls || !shouldResolveReceiverCall(ctx, edge) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, edge)
		if targetName == "" {
			continue
		}
		oldTo := edge.To
		resolved, err := r.resolveReceiverCall(ctx, edge, targetName)
		if err != nil {
			return count, err
		}
		if !resolved || edge.To == oldTo {
			continue
		}
		batch = append(batch, graph_store.EdgeReindex{Edge: edge, OldTo: oldTo})
		count++
	}
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count, err
		}
	}
	return count, nil
}
