package calltarget

import (
	"cmp"
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// sortResolverEdges computes each ordering key once for the current immutable sorting window.
func sortResolverEdges(edges []*basetypes.Edge) {
	if len(edges) < 2 {
		return
	}
	type keyedEdge struct {
		edge *basetypes.Edge
		key  string
	}
	ordered := make([]keyedEdge, len(edges))
	for i, edge := range edges {
		ordered[i] = keyedEdge{edge: edge, key: resolverEdgeKey(edge)}
	}
	slices.SortStableFunc(ordered, func(left, right keyedEdge) int { return cmp.Compare(left.key, right.key) })
	for i := range edges {
		edges[i] = ordered[i].edge
	}
}
