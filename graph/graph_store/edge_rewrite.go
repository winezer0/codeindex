package graph_store

import "github.com/winezer0/parser/basetypes"

// RetargetEdge modifies the edge target and returns a storage reindex description; returns false when the target is unchanged.
func RetargetEdge(edge *basetypes.Edge, newTo string) (EdgeReindex, bool) {
	if edge == nil || newTo == "" || edge.To == newTo {
		return EdgeReindex{}, false
	}
	oldTo := edge.To
	edge.To = newTo
	return EdgeReindex{Edge: edge, OldTo: oldTo}, true
}

// RewriteEdgeTarget atomically expresses single-edge target modification and storage reindexing.
func RewriteEdgeTarget(store GraphMutationPort, edge *basetypes.Edge, newTo string) bool {
	reindex, changed := RetargetEdge(edge, newTo)
	if !changed || store == nil {
		return false
	}
	store.ReindexEdge(reindex.Edge, reindex.OldTo)
	return true
}
