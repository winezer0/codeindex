package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RebindReceiverCalls reruns receiver-based call binding after graph enrichment passes complete.
func (r *Resolver) RebindReceiverCalls() int {
	if r == nil || r.graph == nil {
		return 0
	}
	runCtx := r.runContext()
	ctx := buildResolverContext(runCtx, r.graph)
	count := 0
	var batch []graph_store.EdgeReindex
	for _, edge := range graph_store.ReadAllEdgesOrZero(runCtx, r.graph) {
		if err := runCtx.Err(); err != nil {
			return count
		}
		if edge.Kind != basetypes.EdgeCalls || !shouldResolveReceiverCall(ctx, edge) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, edge)
		if targetName == "" {
			continue
		}
		oldTo := edge.To
		if !r.resolveReceiverCall(ctx, edge, targetName) || edge.To == oldTo {
			continue
		}
		batch = append(batch, graph_store.EdgeReindex{Edge: edge, OldTo: oldTo})
		count++
	}
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count
		}
	}
	return count
}
