package graph_memory

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// ReachableForwardByKinds 按指定边类型做正向可达性遍历（内存参考实现）
// 从初始种子节点开始逐层 BFS 广度优先搜索，仅遍历指定类型的边
// 内存侧纯基于内存集合与切片实现遍历；磁盘后端可将整段 BFS 逻辑合并为一条可变长度匹配查询优化执行效率
func (g *Graph) ReachableForwardByKinds(seeds []string, kinds []basetypes.EdgeKind) map[string]bool {
	if len(seeds) == 0 {
		return nil
	}
	covered := make(map[string]bool, len(seeds))
	frontier := make([]string, 0, len(seeds))
	for _, id := range seeds {
		if id == "" || covered[id] {
			continue
		}
		covered[id] = true
		frontier = append(frontier, id)
	}
	if len(kinds) == 0 {
		return covered
	}
	allowed := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		allowed[k] = struct{}{}
	}
	for len(frontier) > 0 {
		next := frontier[:0:0]
		for _, id := range frontier {
			for _, e := range g.GetOutEdges(id) {
				if e == nil {
					continue
				}
				if _, ok := allowed[e.Kind]; !ok {
					continue
				}
				if !covered[e.To] {
					covered[e.To] = true
					next = append(next, e.To)
				}
			}
		}
		frontier = next
	}
	return covered
}
