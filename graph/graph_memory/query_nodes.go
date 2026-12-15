package graph_memory

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (g *Graph) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := g.queryNodes(query)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// QueryNodes implements the optional structured node-query capability. The
// memory backend keeps the reference semantics; SQLite pushes the same filters
// into SQL to avoid materializing the full graph.
func (g *Graph) queryNodes(query graph_store.NodeQuery) []*basetypes.Node {
	matched := make([]*basetypes.Node, 0)
	for _, node := range g.allNodes() {
		if graph_store.NodeMatchesQuery(node, query) {
			matched = append(matched, node)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		return graph_store.NodeQueryLessFor(query, matched[i], matched[j])
	})
	page := paginateNodes(matched, query.Offset, query.Limit)
	if query.IdentityOnly {
		for i, node := range page {
			page[i] = graph_store.CatalogNodeIdentity(node)
		}
	}
	return page
}

// matchesExactString reports an exact match without changing path case semantics.
func matchesExactString(value string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
func paginateNodes(nodes []*basetypes.Node, offset, limit int) []*basetypes.Node {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(nodes) {
		return nil
	}
	end := len(nodes)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return nodes[offset:end]
}

// QueryEdgesContext filters and paginates persisted edges with reference semantics.
func (g *Graph) QueryEdgesContext(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := make(map[string]*basetypes.Node)
	for _, node := range g.allNodes() {
		if node != nil {
			nodes[node.ID] = node
		}
	}
	matched := make([]*basetypes.Edge, 0)
	for _, edge := range g.allEdges() {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		if graph_store.EdgeMatchesQuery(edge, nodes, query) {
			matched = append(matched, edge)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		return graph_store.EdgeQueryOrderKey(matched[i]) < graph_store.EdgeQueryOrderKey(matched[j])
	})
	return paginateEdges(matched, query.Offset, query.Limit), nil
}

// EdgeQualityStatsQueryContext returns exact persisted-edge quality counts.
func (g *Graph) EdgeQualityStatsQueryContext(ctx context.Context, query graph_store.EdgeQuery) (graph_store.EdgeQualityStats, error) {
	query.Limit, query.Offset = 0, 0
	edges, err := g.QueryEdgesContext(ctx, query)
	if err != nil {
		return graph_store.EdgeQualityStats{}, err
	}
	return graph_store.SummarizeEdgeQuality(edges), nil
}

// paginateEdges applies storage query pagination.
func paginateEdges(edges []*basetypes.Edge, offset, limit int) []*basetypes.Edge {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(edges) {
		return nil
	}
	end := len(edges)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return edges[offset:end]
}
