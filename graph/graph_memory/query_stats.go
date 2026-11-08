package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// StatsQueryContext counts all matching nodes and induced persisted edges without pagination.
// One read lock boundary keeps these aggregates coherent during graph mutation.
func (g *Graph) StatsQueryContext(ctx context.Context, query graph_store.NodeQuery) (graph_store.GraphStats, error) {
	result := graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
	if err := contextErr(ctx); err != nil {
		return result, err
	}
	g.lockAllRead()
	defer g.unlockAllRead()
	selected := make(map[string]struct{})
	for _, shard := range g.shards {
		for _, node := range shard.nodes {
			if err := contextErr(ctx); err != nil {
				return result, err
			}
			if !graph_store.NodeMatchesQuery(node, query) {
				continue
			}
			selected[node.ID] = struct{}{}
			result.TotalNodes++
			result.ByKind[string(node.Kind)]++
			result.ByLanguage[node.Language]++
		}
	}
	for _, shard := range g.shards {
		for from, edges := range shard.outEdges {
			if _, ok := selected[from]; !ok {
				continue
			}
			count, err := countStatisticsEdges(ctx, edges, selected)
			if err != nil {
				return result, err
			}
			result.TotalEdges += count
		}
	}
	return result, contextErr(ctx)
}

// countStatisticsEdges counts only persisted endpoints accepted by the selected node filter.
func countStatisticsEdges(ctx context.Context, edges []*basetypes.Edge, selected map[string]struct{}) (int, error) {
	count := 0
	for _, edge := range edges {
		if err := contextErr(ctx); err != nil {
			return count, err
		}
		if _, ok := selected[edge.To]; ok {
			count++
		}
	}
	return count, nil
}
