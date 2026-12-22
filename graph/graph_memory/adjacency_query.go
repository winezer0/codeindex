package graph_memory

import (
	"context"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextAdjacencyQueryReader = (*Graph)(nil)

// QueryAdjacencyContext selects exact kinds from indexed incident edges without scanning the graph catalog.
func (g *Graph) QueryAdjacencyContext(ctx context.Context, query graph_store.AdjacencyQuery) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	read := g.getOutEdges
	if query.Incoming {
		read = g.getInEdges
	}
	rows := make(map[string][]*basetypes.Edge, len(query.NodeIDs))
	for _, id := range query.NodeIDs {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		if _, found := rows[id]; found || id == "" {
			continue
		}
		edges := read(id)
		if len(query.Kinds) == 0 {
			rows[id] = edges
			continue
		}
		var selected []*basetypes.Edge
		for _, edge := range edges {
			if edge != nil && slices.Contains(query.Kinds, edge.Kind) {
				selected = append(selected, edge)
			}
		}
		rows[id] = selected
	}
	return rows, contextErr(ctx)
}
