package traverse

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// traversalAdjacency belongs to one enumeration with a fixed view, policy and direction.
// Cached evidence precedes all path-specific call-frame and source-slot checks.
type traversalAdjacency struct {
	edges    map[string][]*basetypes.Edge
	rejected map[string]bool
}

// newTraversalAdjacency keeps graph evidence out of engine-wide and cross-query caches.
func newTraversalAdjacency() *traversalAdjacency {
	return &traversalAdjacency{edges: make(map[string][]*basetypes.Edge), rejected: make(map[string]bool)}
}

// read fetches only unseen nodes; empty adjacency is cached as a complete local result.
func (cache *traversalAdjacency) read(ctx context.Context, engine *Engine, ids []string, reverse bool, policy Policy) (map[string][]*basetypes.Edge, map[string]bool, error) {
	missing := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, found := cache.edges[id]; !found {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		if err := cache.populate(ctx, engine, missing, reverse, policy); err != nil {
			return nil, nil, err
		}
	}
	// Only read-only slices escape. State-specific filters allocate their own slices
	// and clone edges before annotating them; they must never change cached evidence.
	rows := make(map[string][]*basetypes.Edge, len(ids))
	rejected := make(map[string]bool, len(ids))
	for _, id := range ids {
		rows[id], rejected[id] = cache.edges[id], cache.rejected[id]
	}
	return rows, rejected, nil
}

// populate stores scoped adjacency only after the whole backend read succeeds.
func (cache *traversalAdjacency) populate(ctx context.Context, engine *Engine, ids []string, reverse bool, policy Policy) error {
	rows, err := engine.traversalEdgesBatch(ctx, ids, reverse, policy)
	if err != nil {
		return err
	}
	rows, rejected, err := engine.scopeTraversalEdges(ctx, rows, reverse, policy.Scope, policy.TraversalBoundary)
	if err != nil {
		return err
	}
	if policy.Profile == basetypes.FlowCall {
		for _, id := range ids {
			rows[id], err = identityCache(ctx).retain(rows[id], true)
			if err != nil {
				return err
			}
		}
	}
	for _, id := range ids {
		cache.edges[id], cache.rejected[id] = rows[id], rejected[id]
	}
	return nil
}
