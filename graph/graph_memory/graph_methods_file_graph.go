package graph_memory

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// GetFileSubGraph 获取指定文件对应的子图（节点 + 关联边）
// 内存侧为参考实现：依托文件索引、节点出/入边索引完成遍历，
// 逻辑与引擎兜底查询路径一致；封装为统一方法后，磁盘后端可将全量遍历合并为单次查询
func (g *Graph) GetFileSubGraph(filePath string) ([]*basetypes.Node, []*basetypes.Edge) {
	if filePath == "" {
		return nil, nil
	}
	nodes := g.GetFileNodes(filePath)
	if len(nodes) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	outByID := g.GetOutEdgesByNodeIDs(ids)
	inByID := g.GetInEdgesByNodeIDs(ids)
	type edgeKey struct {
		from string
		to   string
		kind basetypes.EdgeKind
	}
	seen := make(map[edgeKey]struct{}, 2*len(ids))
	edges := make([]*basetypes.Edge, 0, 2*len(ids))
	add := func(e *basetypes.Edge) {
		if e == nil {
			return
		}
		k := edgeKey{from: e.From, to: e.To, kind: e.Kind}
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		edges = append(edges, e)
	}
	for _, id := range ids {
		for _, e := range outByID[id] {
			add(e)
		}
		for _, e := range inByID[id] {
			add(e)
		}
	}
	return nodes, edges
}

// GetFileSubGraphCounts 统计指定文件子图的节点与边数量
// 内存侧直接复用 GetFileSubGraph 结果并取边总数；
// 节点索引查询本身已是常数时间，
// 该接口主要为对齐存储层能力，磁盘后端可省去实体数据组装，仅返回计数以优化性能
func (g *Graph) GetFileSubGraphCounts(filePath string) ([]*basetypes.Node, int) {
	nodes, edges := g.GetFileSubGraph(filePath)
	return nodes, len(edges)
}
