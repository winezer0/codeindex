package calltarget

import (
	"cmp"
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// sortResolverEdges computes each ordering key once for the current immutable sorting window.
func sortResolverEdges(edges []*basetypes.Edge) {
	sortResolverValues(edges, resolverEdgeKey)
}

// sortResolverEdgeSubsequence restores the full-context order for one consumed edge kind.
func sortResolverEdgeSubsequence(edges []*basetypes.Edge, kind basetypes.EdgeKind) {
	count := 0
	for _, edge := range edges {
		if edge != nil && edge.Kind == kind {
			count++
		}
	}
	if count < 2 {
		return
	}
	positions := make([]int, 0, count)
	ordered := make([]*basetypes.Edge, 0, count)
	for i, edge := range edges {
		if edge != nil && edge.Kind == kind {
			positions = append(positions, i)
			ordered = append(ordered, edge)
		}
	}
	sortResolverEdges(ordered)
	for i, position := range positions {
		edges[position] = ordered[i]
	}
}

// sortPendingJavaParentEdges preserves only the ordered relation sequence consumed by Java inheritance.
func sortPendingJavaParentEdges(ctx *ResolverContext) {
	if ctx == nil {
		return
	}
	for nodeID, edges := range ctx.outEdgesByNode {
		node := ctx.nodeByID[nodeID]
		if node == nil || node.Language != basetypes.LanguageJava {
			continue
		}
		sortResolverEdgeSubsequence(edges, basetypes.EdgeExtends)
	}
}

// sortResolverNodes preserves the legacy stable order within one immutable sorting window.
func sortResolverNodes(nodes []*basetypes.Node) {
	sortResolverValues(nodes, resolverNodeKey)
}

// sortResolverValues computes expensive string keys once without retaining them across mutations.
func sortResolverValues[T any](values []T, key func(T) string) {
	if len(values) < 2 {
		return
	}
	type keyedValue struct {
		value T
		key   string
	}
	ordered := make([]keyedValue, len(values))
	for i, value := range values {
		ordered[i] = keyedValue{value: value, key: key(value)}
	}
	slices.SortStableFunc(ordered, func(left, right keyedValue) int { return cmp.Compare(left.key, right.key) })
	for i := range values {
		values[i] = ordered[i].value
	}
}
