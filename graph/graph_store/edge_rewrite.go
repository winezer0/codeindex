package graph_store

import "github.com/winezer0/parser/basetypes"

// RetargetEdge 修改边目标并返回存储重索引描述；目标未变化时返回 false。
func RetargetEdge(edge *basetypes.Edge, newTo string) (EdgeReindex, bool) {
	if edge == nil || newTo == "" || edge.To == newTo {
		return EdgeReindex{}, false
	}
	oldTo := edge.To
	edge.To = newTo
	return EdgeReindex{Edge: edge, OldTo: oldTo}, true
}

// RewriteEdgeTarget 原子表达单条边目标修改和存储重索引。
func RewriteEdgeTarget(store Store, edge *basetypes.Edge, newTo string) bool {
	reindex, changed := RetargetEdge(edge, newTo)
	if !changed || store == nil {
		return false
	}
	store.ReindexEdge(reindex.Edge, reindex.OldTo)
	return true
}
