package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetConstantValues 内存版实现常量数据批量写入接口
// 批量存入指定仓库的常量数据（节点ID对应字面值），重复节点会直接覆盖原有数据
// 传入空数据则不执行任何操作
func (g *Graph) BulkSetConstantValues(repoPrefix string, rows []graph_store.ConstantValueRow) error {
	if len(rows) == 0 {
		return nil
	}
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()
	if g.constValues == nil {
		g.constValues = make(map[string]constValueEntry, len(rows))
	}
	for _, r := range rows {
		if r.NodeID == "" {
			continue
		}
		g.constValues[r.NodeID] = constValueEntry{repoPrefix: repoPrefix, filePath: r.FilePath, value: r.Value}
	}
	return nil
}

// DeleteConstantValuesByFiles 内存版实现常量数据按文件删除接口
// 根据指定仓库前缀与文件路径列表，批量删除对应文件下所有常量数据
// 用于文件重新索引场景，确保旧常量数据被完整清理
func (g *Graph) DeleteConstantValuesByFiles(repoPrefix string, files []string) error {
	// 文件列表为空，直接返回，不执行操作
	if len(files) == 0 {
		return nil
	}

	// 将文件列表转为集合，提升查询匹配效率
	fileSet := make(map[string]struct{}, len(files))
	for _, f := range files {
		fileSet[f] = struct{}{}
	}

	// 加专属互斥锁，保证并发安全
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()

	// 遍历所有常量数据，匹配仓库与文件后执行删除
	for id, entry := range g.constValues {
		// 跳过非目标仓库的数据
		if entry.repoPrefix != repoPrefix {
			continue
		}
		// 文件命中则删除该条常量记录
		if _, ok := fileSet[entry.filePath]; ok {
			delete(g.constValues, id)
		}
	}
	return nil
}

// ConstantValuesByNodeIDs 内存版实现常量数据查询接口
// 根据节点ID列表批量查询对应常量值，无匹配数据的节点ID会自动忽略
// 该方法始终返回非空映射表，且不会返回错误
func (g *Graph) ConstantValuesByNodeIDs(nodeIDs []string) (map[string]string, error) {
	// 按传入ID数量预分配结果集容量，优化内存
	out := make(map[string]string, len(nodeIDs))
	// 传入空ID列表，直接返回空映射
	if len(nodeIDs) == 0 {
		return out, nil
	}

	// 加专属互斥锁，保证并发读写安全
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()

	// 遍历节点ID，查询并收集常量值
	for _, id := range nodeIDs {
		if entry, ok := g.constValues[id]; ok {
			out[id] = entry.value
		}
	}
	return out, nil
}
