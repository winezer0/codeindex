package graph_store

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
	"github.com/winezer0/parser/modelutils/graphcopy"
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
	return graphcopy.CloneEdge(edge)
}

// CloneMeta returns a deep copy of graph metadata values supported by the parser contract.
func CloneMeta(value map[string]any) map[string]any {
	return graphcopy.CloneMeta(value)
}
func cloneArity(value *basetypes.ArityRange) *basetypes.ArityRange {
	if value == nil {
		return nil
	}
	copy := *value
	if value.Max != nil {
		max := *value.Max
		copy.Max = &max
	}
	return &copy
}
