package calltarget

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// discardResolverEdge defers removals and prevents obsolete working edges from re-entering later passes.
func (r *Resolver) discardResolverEdge(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	if ctx.discardedEdges == nil {
		ctx.discardedEdges = make(map[*basetypes.Edge]basetypes.EdgeKey)
	}
	if _, present := ctx.discardedEdges[edge]; !present {
		ctx.discardedEdges[edge] = basetypes.EdgeKeyOf(edge)
	}
	return true
}

// publishResolverMutations commits duplicate removals and surviving replacements together.
func (r *Resolver) publishResolverMutations(ctx *ResolverContext, removals []basetypes.EdgeKey, attributes map[*basetypes.Edge]struct{}) error {
	if len(removals) == 0 && len(ctx.discardedEdges) == 0 {
		if len(ctx.pendingReindexes) > 0 {
			if err := r.graph.ReindexEdgesContext(ctx.context, ctx.pendingReindexes); err != nil {
				return err
			}
		}
		for edge := range attributes {
			if err := r.graph.PersistEdgeAttributesContext(ctx.context, edge); err != nil {
				return err
			}
		}
		return nil
	}
	// All producers append to one chronological queue, so normalization retains
	// the first persisted key even when both endpoints have changed repeatedly.
	batch, err := graph_store.NormalizeEdgeReindexes(ctx.pendingReindexes)
	if err != nil {
		return err
	}
	kept := batch[:0]
	for _, update := range batch {
		if _, discarded := ctx.discardedEdges[update.Original]; discarded {
			ctx.discardedEdges[update.Original] = *update.OldKey
			continue
		}
		kept = append(kept, update)
	}
	batch = kept

	mutation := basetypes.EdgeMutation{}
	seen := make(map[basetypes.EdgeKey]struct{}, len(removals)+len(ctx.discardedEdges))
	appendRemoval := func(key basetypes.EdgeKey) {
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			mutation.RemoveKeys = append(mutation.RemoveKeys, key)
		}
	}
	for _, key := range removals {
		appendRemoval(key)
	}
	for _, key := range ctx.discardedEdges {
		appendRemoval(key)
	}
	kept = batch[:0]
	for _, update := range batch {
		if _, removed := seen[*update.OldKey]; !removed {
			kept = append(kept, update)
		}
	}
	batch = kept
	mutation.Replacements = graph_store.EdgeMutationFromReindexes(batch).Replacements
	replaced := make(map[*basetypes.Edge]struct{}, len(batch))
	for _, update := range batch {
		replaced[update.Original] = struct{}{}
	}
	for edge := range attributes {
		if _, removed := seen[basetypes.EdgeKeyOf(edge)]; removed {
			continue
		}
		if _, discarded := ctx.discardedEdges[edge]; discarded {
			continue
		}
		if _, alreadyReplaced := replaced[edge]; !alreadyReplaced {
			mutation.UpsertEdges = append(mutation.UpsertEdges, edge)
		}
	}
	if _, err := r.graph.ApplyEdgeMutationContext(ctx.context, mutation); err != nil {
		return err
	}
	graph_store.CommitReindexOriginals(batch)
	return nil
}
