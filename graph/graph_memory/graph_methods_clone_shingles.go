package graph_memory

// BulkSetCloneShingles 内存版实现：符号指纹批量写入接口
// 批量存入指定仓库下所有节点的指纹数据（节点ID → 指纹数组），直接覆盖原有旧数据。
// 内部会对传入切片进行深拷贝，避免外部后续修改原切片，导致内存存储数据被篡改。
// 传入空数据集合则直接结束，不执行任何操作。
func (g *Graph) BulkSetCloneShingles(repoPrefix string, rows map[string][]uint64) error {
	if len(rows) == 0 {
		return nil
	}
	g.cloneShinglesMu.Lock()
	defer g.cloneShinglesMu.Unlock()
	if g.cloneShingles == nil {
		g.cloneShingles = make(map[string]cloneShingleEntry, len(rows))
	}
	for id, sh := range rows {
		cp := make([]uint64, len(sh))
		copy(cp, sh)
		g.cloneShingles[id] = cloneShingleEntry{repoPrefix: repoPrefix, shingles: cp}
	}
	return nil
}

// DeleteCloneShingles 内存实现：符号指纹数据删除接口
// 根据传入节点ID列表删除对应指纹数据；传入空列表不执行操作，不存在的节点ID自动忽略
func (g *Graph) DeleteCloneShingles(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.cloneShinglesMu.Lock()
	defer g.cloneShinglesMu.Unlock()
	for _, id := range nodeIDs {
		if id == "" {
			continue
		}
		delete(g.cloneShingles, id)
	}
	return nil
}

// LoadCloneShingles 内存实现：符号指纹数据读取接口
// 读取指定仓库前缀下的所有节点指纹数据，返回全新映射表。
// 内部对指纹切片执行深拷贝，避免调用方篡改原始存储数据。
// 接口永远返回非空映射(无数据则为空map)，且不会返回错误。
func (g *Graph) LoadCloneShingles(repoPrefix string) (map[string][]uint64, error) {
	g.cloneShinglesMu.Lock()
	defer g.cloneShinglesMu.Unlock()
	out := make(map[string][]uint64)
	for id, entry := range g.cloneShingles {
		if entry.repoPrefix != repoPrefix {
			continue
		}
		cp := make([]uint64, len(entry.shingles))
		copy(cp, entry.shingles)
		out[id] = cp
	}
	return out, nil
}
