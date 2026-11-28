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
