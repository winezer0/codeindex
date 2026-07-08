package graph_memory

// InDegreeForNodes 是对 InDegreeForNodesNodes 功能的内存引用实现。
// 它直接遍历每个目标的入边桶，使用与磁盘后端相同的算术运算，将结果汇总为单个服务器端的计数。
func (g *Graph) InDegreeForNodes(ids []string) map[string]int {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]int, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		c := len(g.GetInEdges(id))
		if c == 0 {
			continue
		}
		out[id] = c
	}
	return out
}
