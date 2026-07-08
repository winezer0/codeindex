package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetCoverage 内存实现：代码覆盖率数据批量写入接口
// 批量存入指定仓库的代码覆盖率统计数据，相同节点ID会直接覆盖原有记录
func (g *Graph) BulkSetCoverage(repoPrefix string, rows []graph_store.CoverageEnrichment) error {
	if len(rows) == 0 {
		return nil
	}
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	if g.coverageEnrich == nil {
		g.coverageEnrich = make(map[string]graph_store.CoverageEnrichment, len(rows))
	}
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.coverageEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteCoverage 内存实现：代码覆盖率数据删除接口
// 根据节点ID列表批量删除对应覆盖率统计数据
func (g *Graph) DeleteCoverage(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.coverageEnrich, id)
		}
	}
	return nil
}

// CoverageRows 代码覆盖率数据查询接口（与活跃度查询逻辑一致）
// 传入空仓库前缀时，返回全仓库所有覆盖率数据；指定仓库则仅返回对应仓库数据
func (g *Graph) CoverageRows(repoPrefix string) []graph_store.CoverageEnrichment {
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	out := make([]graph_store.CoverageEnrichment, 0, len(g.coverageEnrich))
	for _, r := range g.coverageEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
