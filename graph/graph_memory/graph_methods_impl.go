package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// IfaceImplementsRows 内存实现：查询类型与接口的实现关系
// 先索引包含方法元数据的接口节点，再遍历实现类型的关联边，组装返回类型-接口-接口元数据结果集
func (g *Graph) IfaceImplementsRows() []graph_store.IfaceImplementsRow {
	// 1. 构建接口ID → 接口元数据 索引表
	// 提前缓存接口信息，将后续边遍历复杂度由 O(边数×接口数) 优化为 O(边数)
	ifaceMeta := make(map[string]map[string]any)
	for n := range g.NodesByKind(basetypes.KindInterface) {
		// 过滤空节点、无元数据、不含 methods 字段的无效接口
		if n == nil || n.Meta == nil {
			continue
		}
		if _, ok := n.Meta[basetypes.MetaMethods]; !ok {
			continue
		}
		ifaceMeta[n.ID] = n.Meta
	}

	// 无有效接口数据，直接返回 nil
	if len(ifaceMeta) == 0 {
		return nil
	}

	var out []graph_store.IfaceImplementsRow

	// 2. 遍历所有「实现」类型的关联边
	for e := range g.EdgesByKind(basetypes.EdgeImplements) {
		if e == nil {
			continue
		}
		// 边目标节点必须是已缓存的有效接口
		meta, ok := ifaceMeta[e.To]
		if !ok {
			continue
		}

		// 组装结果行：实现类型ID、接口ID、接口完整元数据
		out = append(out, graph_store.IfaceImplementsRow{
			TypeID:    e.From,
			IfaceID:   e.To,
			IfaceMeta: meta,
		})
	}

	return out
}
