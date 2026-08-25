package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolvePendingDataflowFacts consumes compact parser facts without ever
// inserting an Edge whose source is unresolved.
func (r *Resolver) ResolvePendingDataflowFacts(ctx context.Context, facts []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
	if r == nil || r.graph == nil || len(facts) == 0 {
		return facts, 0, nil
	}
	if ctx == nil {
		return facts, 0, graph_store.ErrNilContext
	}
	resolverCtx, err := buildResolverContext(ctx, r.graph)
	if err != nil {
		return facts, 0, err
	}
	remaining := make([]basetypes.DataflowFact, 0, len(facts))
	resolved := 0
	for _, fact := range facts {
		if err := ctx.Err(); err != nil {
			return append(remaining, fact), resolved, err
		}
		pending := fact.ToEdge(fact.SourceKey)
		if pending == nil || !basetypes.IsCanonicalUnresolvedTarget(pending.From) {
			remaining = append(remaining, fact)
			continue
		}
		name := unresolvedFromName(pending.From)
		if name == "" {
			remaining = append(remaining, fact)
			continue
		}
		from, err := r.resolveUnresolvedFromCandidate(resolverCtx, pending, name)
		if err != nil {
			return append(remaining, fact), resolved, err
		}
		if from == "" || basetypes.IsCanonicalUnresolvedTarget(from) || resolverCtx.nodeByID[from] == nil {
			remaining = append(remaining, fact)
			continue
		}
		if basetypes.IsResolvedTarget(pending.To) && resolverCtx.nodeByID[pending.To] == nil {
			remaining = append(remaining, fact)
			continue
		}
		finalEdge := fact.ToEdge(from)
		if finalEdge.Origin == "" {
			finalEdge.Origin = basetypes.OriginASTResolved
		}
		if err := r.graph.AddEdgeContext(ctx, finalEdge); err != nil {
			return append(remaining, fact), resolved, err
		}
		resolved++
	}
	return remaining, resolved, nil
}
