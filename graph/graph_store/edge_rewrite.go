package graph_store

import (
	"context"
	"errors"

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
	reindex, changed := RetargetEdge(edge, newTo)
	if !changed || store == nil {
		return false, nil
	}
	if reindex.OldKey == nil {
		return false, errors.New("edge reindex missing old key")
	}
	if err := store.ReindexEdgeByKeyContext(ctx, *reindex.OldKey, reindex.Edge); err != nil {
		return false, err
	}
	return true, nil
}
