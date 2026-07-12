package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetChurn 内存实现：代码变更活跃度数据批量写入接口
// 变更活跃度为纯值类型，直接存储引用即可，无需执行深拷贝
func (g *Graph) BulkSetChurn(repoPrefix string, rows []graph_store.ChurnEnrichment) error {
	// 无待写入数据，直接返回
	if len(rows) == 0 {
		return nil
	}

	// 加专属互斥锁，保障并发安全
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()

	// 懒初始化存储映射，预分配容量提升性能
	if g.churnEnrich == nil {
		g.churnEnrich = make(map[string]graph_store.ChurnEnrichment, len(rows))
	}

	// 遍历写入数据，统一绑定仓库标识，重复节点自动覆盖旧值
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.churnEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteChurn 内存实现：代码变更活跃度数据删除接口
// 根据节点ID列表批量删除对应的活跃度统计数据
func (g *Graph) DeleteChurn(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.churnEnrich, id)
		}
	}
	return nil
}

// ChurnRows 内存实现：代码变更活跃度数据查询接口
// 根据仓库前缀查询对应活跃度数据；传入空仓库标识，则返回全仓库所有数据
func (g *Graph) ChurnRows(repoPrefix string) []graph_store.ChurnEnrichment {
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()
	out := make([]graph_store.ChurnEnrichment, 0, len(g.churnEnrich))
	for _, r := range g.churnEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
