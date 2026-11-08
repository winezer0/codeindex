package fullvalueflow

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type adjacencyKey struct {
	id       string
	incoming bool
}

// queryAdjacentEdges uses the canonical merged adjacency when structured pushdown is unavailable.
// Resolver queries contain one exact endpoint and one kind; this is not a generic catalog adapter.
// The traversal budget still bounds accepted work, but an adjacency reader may materialize a larger list.
func (c *candidateCollector) queryAdjacentEdges(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	key := adjacencyKey{}
	switch {
	case len(query.FromIDs) == 1 && len(query.ToIDs) == 0:
		key.id = query.FromIDs[0]
	case len(query.ToIDs) == 1 && len(query.FromIDs) == 0:
		key.id, key.incoming = query.ToIDs[0], true
	default:
		return nil, graph_store.ErrContextReaderUnavailable
	}
	if len(query.Kinds) != 1 || query.Limit <= 0 {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	edges, err := c.readAdjacency(ctx, key)
	if err != nil {
		return nil, err
	}
	selected := make([]*basetypes.Edge, 0, min(len(edges), query.Limit))
	for _, edge := range edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edge != nil && edge.Kind == query.Kinds[0] {
			selected = append(selected, edge)
		}
	}
	// Match the native memory query's stable endpoint/kind/file/alias order.
	sort.SliceStable(selected, func(i, j int) bool {
		return graph_store.EdgeQueryOrderKey(selected[i]) < graph_store.EdgeQueryOrderKey(selected[j])
	})
	if len(selected) > query.Limit {
		selected = selected[:query.Limit]
	}
	return selected, ctx.Err()
}

// readAdjacency shares one merged read across relation kinds within the immutable request lease.
func (c *candidateCollector) readAdjacency(ctx context.Context, key adjacencyKey) ([]*basetypes.Edge, error) {
	if c.adjacency == nil {
		c.adjacency = make(map[adjacencyKey][]*basetypes.Edge)
	}
	if edges, exists := c.adjacency[key]; exists {
		return edges, nil
	}
	var edges []*basetypes.Edge
	var err error
	if key.incoming {
		edges, err = graph_store.ReadInEdgesStrict(ctx, c.reader, key.id)
	} else {
		edges, err = graph_store.ReadOutEdgesStrict(ctx, c.reader, key.id)
	}
	if err != nil {
		return nil, err
	}
	c.adjacency[key] = edges
	return edges, nil
}
