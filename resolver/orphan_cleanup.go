package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// cleanupOrphanSyntheticNodes removes synthetic nodes that no persisted edge targets.
// Retargeting an edge can leave the old synthetic target unreachable; retaining it
// pollutes name indexes and lets later resolver passes treat stale evidence as live.
func (r *Resolver) cleanupOrphanSyntheticNodes(ctx context.Context) (int, error) {
	if r == nil || r.graph == nil {
		return 0, nil
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, r.graph)
	if err != nil {
		return 0, err
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, r.graph)
	if err != nil {
		return 0, err
	}
	targeted := make(map[string]struct{}, len(edges))
	for _, edge := range edges {
		if edge != nil && edge.To != "" {
			targeted[edge.To] = struct{}{}
		}
	}
	orphans := make([]string, 0)
	for _, node := range nodes {
		if node == nil || node.ID == "" || !orphanSyntheticNode(node) {
			continue
		}
		if _, ok := targeted[node.ID]; !ok {
			orphans = append(orphans, node.ID)
		}
	}
	if len(orphans) == 0 {
		return 0, nil
	}
	nodesRemoved, _, err := r.graph.RemoveNodesByIDContext(ctx, orphans)
	return nodesRemoved, err
}

func orphanSyntheticNode(node *basetypes.Node) bool {
	if node == nil || node.Meta == nil {
		return false
	}
	synthetic, _ := node.Meta[basetypes.MetaSynthetic].(bool)
	return synthetic
}
