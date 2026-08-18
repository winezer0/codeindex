package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// RetargetEdge modifies the edge target and returns a storage reindex description; returns false when the target is unchanged.
func RetargetEdge(edge *basetypes.Edge, newTo string) (EdgeReindex, bool) {
	if edge == nil || newTo == "" || edge.To == newTo {
		return EdgeReindex{}, false
	}
	oldTo := edge.To
	oldKey := basetypes.EdgeKeyOf(edge)
	edge.To = newTo
	return EdgeReindex{Edge: edge, OldTo: oldTo, OldKey: &oldKey}, true
}

// RewriteEdgeTarget atomically expresses single-edge target modification and storage reindexing.
func RewriteEdgeTarget(ctx context.Context, store MutationWriter, edge *basetypes.Edge, newTo string) (bool, error) {
	reindex, changed := RetargetEdge(edge, newTo)
	if !changed || store == nil {
		return false, nil
	}
	if reindex.OldKey != nil {
		if err := store.ReindexEdgeByKeyContext(ctx, *reindex.OldKey, reindex.Edge); err != nil {
			return false, err
		}
		return true, nil
	}
	if err := store.ReindexEdgeContext(ctx, reindex.Edge, reindex.OldTo); err != nil {
		return false, err
	}
	return true, nil
}
