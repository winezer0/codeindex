package graph_memory

import (
	"context"
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// NodesByKind 遍历指定类型的节点。
func (g *Graph) nodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, node := range g.allNodes() {
			if node != nil && node.Kind == kind && !yield(node) {
				return
			}
		}
	}
}

// GetNodesByIDs 批量读取存在的节点并忽略空 ID 与重复 ID。
func (g *Graph) getNodesByIDs(ids []string) map[string]*basetypes.Node {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]*basetypes.Node, len(ids))
	for _, id := range ids {
		if id == "" || out[id] != nil {
			continue
		}
		if node := g.getNode(id); node != nil {
			out[id] = node
		}
	}
	return out
}

// FindNodesByNames 批量按名称读取节点。
func (g *Graph) findNodesByNames(names []string) map[string][]*basetypes.Node {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string][]*basetypes.Node, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, exists := out[name]; exists {
			continue
		}
		if matches := g.findNodesByName(name); len(matches) > 0 {
			out[name] = matches
		}
	}
	return out
}

// NodeFanCounts 批量计算指定节点的 fan-in 与 fan-out。
func (g *Graph) NodeFanCountsContext(
	ctx context.Context,
	ids []string,
	fanInKinds []basetypes.EdgeKind,
	fanOutKinds []basetypes.EdgeKind,
) ([]graph_store.NodeFanRow, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	inSet := edgeKindSet(fanInKinds)
	outSet := edgeKindSet(fanOutKinds)
	seen := make(map[string]struct{}, len(ids))
	out := make([]graph_store.NodeFanRow, 0, len(ids))
	for _, id := range ids {
		if id == "" || g.getNode(id) == nil {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		row := graph_store.NodeFanRow{NodeID: id}
		row.FanIn = countFanEdges(g.getInEdges(id), inSet)
		row.FanOut = countFanEdges(g.getOutEdges(id), outSet)
		out = append(out, row)
	}
	return out, contextErr(ctx)
}

func edgeKindSet(kinds []basetypes.EdgeKind) map[basetypes.EdgeKind]struct{} {
	out := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, kind := range kinds {
		out[kind] = struct{}{}
	}
	return out
}

func countFanEdges(edges []*basetypes.Edge, kinds map[basetypes.EdgeKind]struct{}) int {
	if len(kinds) == 0 {
		return 0
	}
	count := 0
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if _, exists := kinds[edge.Kind]; exists {
			count++
		}
	}
	return count
}

// GetNodeByQualName 按完全限定名读取节点。
func (g *Graph) getNodeByQualName(qualName string) *basetypes.Node {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	for _, shard := range g.shards {
		shard.mu.RLock()
		node := shard.byQual[qualName]
		shard.mu.RUnlock()
		if node != nil {
			return node
		}
	}
	return nil
}
