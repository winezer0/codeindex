package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// IfaceImplementsRows memory implementation: queries the implementation relationship between types and interfaces.
// First indexes interface nodes that contain method metadata, then iterates over the associated edges of implementing types,
// assembling the result set of type-interface-interface metadata.
func (g *Graph) IfaceImplementsRows() []graph_store.IfaceImplementsRow {
	// 1. Build interface ID -> interface metadata index table.
	// Caching interface info in advance optimizes the subsequent edge traversal complexity from O(edges * interfaces) to O(edges).
	ifaceMeta := make(map[string]map[string]any)
	for n := range g.NodesByKind(basetypes.KindInterface) {
		// Filter out invalid interfaces: nil nodes, nil metadata, or missing methods field.
		if n == nil || n.Meta == nil {
			continue
		}
		if _, ok := n.Meta[basetypes.MetaMethods]; !ok {
			continue
		}
		ifaceMeta[n.ID] = n.Meta
	}

	// No valid interface data, return nil directly.
	if len(ifaceMeta) == 0 {
		return nil
	}

	var out []graph_store.IfaceImplementsRow

	// 2. Iterate over all edges of the "implements" kind.
	for e := range g.EdgesByKind(basetypes.EdgeImplements) {
		if e == nil {
			continue
		}
		// The edge target node must be a cached valid interface.
		meta, ok := ifaceMeta[e.To]
		if !ok {
			continue
		}

		// Assemble result row: implementing type ID, interface ID, full interface metadata.
		out = append(out, graph_store.IfaceImplementsRow{
			TypeID:    e.From,
			IfaceID:   e.To,
			IfaceMeta: meta,
		})
	}

	return out
}
