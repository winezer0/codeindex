package graph_store

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

// CloneNode returns an independent copy of a graph node.
func CloneNode(node *basetypes.Node) *basetypes.Node {
	if node == nil {
		return nil
	}
	copy := *node
	copy.ArgCount = cloneArity(node.ArgCount)
	copy.Meta = CloneMeta(node.Meta)
	copy.AccessBoundaries = callable.AccessBoundaries(node)
	return &copy
}

// CloneEdge returns an independent copy of a graph edge.
func CloneEdge(edge *basetypes.Edge) *basetypes.Edge {
	if edge == nil {
		return nil
	}
	copy := *edge
	copy.ArgCount = cloneArity(edge.ArgCount)
	copy.Vias = append([]string(nil), edge.Vias...)
	copy.Meta = CloneMeta(edge.Meta)
	return &copy
}

// CloneMeta returns a deep copy of graph metadata values supported by the parser contract.
func CloneMeta(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	copy := make(map[string]any, len(value))
	for key, item := range value {
		copy[key] = cloneMetaValue(item)
	}
	return copy
}
func cloneArity(value *basetypes.ArityRange) *basetypes.ArityRange {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
func cloneMetaValue(value any) any {
	switch item := value.(type) {
	case map[string]any:
		return CloneMeta(item)
	case []any:
		copy := make([]any, len(item))
		for i, child := range item {
			copy[i] = cloneMetaValue(child)
		}
		return copy
	case []string:
		return append([]string(nil), item...)
	default:
		return value
	}
}
