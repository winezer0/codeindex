package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// ClassHierarchyTraverse 类层级遍历（内存参考实现），对应 ClassHierarchyTraverser 存储接口
// 基于 BFS 广度优先遍历类继承/实现层级，按指定边类型、最大深度做截断；
// 记录每条路径完整节点链路与途经边类型，磁盘后端可直接替换为变长匹配查询
//
// 方向说明：up 沿出边向上遍历；down 沿入边向下遍历
func (g *Graph) ClassHierarchyTraverse(
	seedID string,
	direction string,
	kinds []basetypes.EdgeKind,
	depth int,
) []graph_store.ClassHierarchyRow {
	if seedID == "" || depth <= 0 || len(kinds) == 0 {
		return nil
	}
	kset := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	if len(kset) == 0 {
		return nil
	}
	if g.GetNode(seedID) == nil {
		return nil
	}
	walkUp := direction == "up"
	walkDown := direction == "down"
	if !walkUp && !walkDown {
		return nil
	}
	type queued struct {
		id        string
		path      []string
		edgeKinds []basetypes.EdgeKind
		hops      int
	}
	visited := map[string]struct{}{seedID: {}}
	queue := []queued{{id: seedID, path: nil, edgeKinds: nil, hops: 0}}
	var out []graph_store.ClassHierarchyRow
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hops >= depth {
			continue
		}
		var edges []*basetypes.Edge
		if walkUp {
			edges = g.GetOutEdges(cur.id)
		} else {
			edges = g.GetInEdges(cur.id)
		}
		for _, e := range edges {
			if e == nil {
				continue
			}
			if _, ok := kset[e.Kind]; !ok {
				continue
			}
			var nb string
			if walkUp {
				nb = e.To
			} else {
				nb = e.From
			}
			if nb == "" {
				continue
			}
			if _, ok := visited[nb]; ok {
				continue
			}
			visited[nb] = struct{}{}
			newPath := append([]string(nil), cur.path...)
			newPath = append(newPath, nb)
			newKinds := append([]basetypes.EdgeKind(nil), cur.edgeKinds...)
			newKinds = append(newKinds, e.Kind)
			out = append(out, graph_store.ClassHierarchyRow{
				Path:      newPath,
				EdgeKinds: newKinds,
			})
			queue = append(queue, queued{id: nb, path: newPath, edgeKinds: newKinds, hops: cur.hops + 1})
		}
	}
	return out
}
