package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// NewEdgeReindex captures the complete edge identity before the caller mutates the edge.
func NewEdgeReindex(edge *basetypes.Edge, oldKey basetypes.EdgeKey) EdgeReindex {
	return EdgeReindex{Edge: edge, OldKey: &oldKey}
}

// RetargetEdge modifies the edge target and returns a storage reindex description; returns false when the target is unchanged.
func RetargetEdge(edge *basetypes.Edge, newTo string) (EdgeReindex, bool) {
	if edge == nil || newTo == "" || edge.To == newTo {
		return EdgeReindex{}, false
	}
	oldKey := basetypes.EdgeKeyOf(edge)
	edge.To = newTo
	return EdgeReindex{Edge: edge, OldKey: &oldKey}, true
}

// RewriteEdgeTarget atomically expresses single-edge target modification and storage reindexing.
func RewriteEdgeTarget(ctx context.Context, store MutationWriter, edge *basetypes.Edge, newTo string) (bool, error) {
	if edge == nil {
		return false, nil
	}
	oldTo := edge.To
	reindex, changed := RetargetEdge(edge, newTo)
	if !changed || store == nil {
		return false, nil
	}
	if err := store.ReindexEdgesContext(ctx, []EdgeReindex{reindex}); err != nil {
		edge.To = oldTo
		return false, err
	}
	return true, nil
}
