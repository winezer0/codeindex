package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

var _ graph_store.NodeOrdinalReader = (*Graph)(nil)

// NodeOrdinalsContext returns node ordinals in input order from one graph view.
func (g *Graph) NodeOrdinalsContext(ctx context.Context, ids []string) (graph_store.NodeOrdinalScope, []int64, error) {
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	scope, err := g.nodeOrdinalScope(ctx)
	if err != nil {
		return scope, nil, err
	}
	result := make([]int64, len(ids))
	for i, id := range ids {
		result[i] = g.nodeOrdinals.Ordinal(id)
	}
	return scope, result, contextErr(ctx)
}

// NodeIDsByOrdinalContext returns canonical node IDs in input order.
func (g *Graph) NodeIDsByOrdinalContext(ctx context.Context, ordinals []int64) (graph_store.NodeOrdinalScope, []string, error) {
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	scope, err := g.nodeOrdinalScope(ctx)
	if err != nil {
		return scope, nil, err
	}
	result := make([]string, len(ordinals))
	for i, ordinal := range ordinals {
		result[i] = g.nodeOrdinals.ID(ordinal)
	}
	return scope, result, contextErr(ctx)
}

// nodeOrdinalScope reads the snapshot identity under the caller's snapshot lock.
func (g *Graph) nodeOrdinalScope(ctx context.Context) (graph_store.NodeOrdinalScope, error) {
	snapshot, err := g.SnapshotIdentityContext(ctx)
	if err != nil {
		return graph_store.NodeOrdinalScope{}, err
	}
	return graph_store.NodeOrdinalScope{Namespace: g.snapshotNamespace, Snapshot: snapshot}, nil
}
