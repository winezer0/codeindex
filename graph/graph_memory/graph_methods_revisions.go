package graph_memory

// EdgeIdentityRevisions 返回图谱生命周期内，带溯源信息的边身份累计变更次数
// 该计数由 SetEdgeProvenance、AddEdge 原地更新边的路径共同驱动；数值单调递增，不会递减
// 全量重建索引导致边销毁重建时，该计数器也不会回滚
// 对外提供给图谱统计模块，作为检测溯源信息频繁变动的观测指标
func (g *Graph) EdgeIdentityRevisions() int {
	return int(g.edgeIdentityRevisions.Load())
}
