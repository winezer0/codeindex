package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetReleases 内存实现：版本发布信息批量写入接口
// 批量存入指定仓库的代码版本发布统计数据，相同节点ID会覆盖原有记录
func (g *Graph) BulkSetReleases(repoPrefix string, rows []graph_store.ReleaseEnrichment) error {
	if len(rows) == 0 {
		return nil
	}
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	if g.releaseEnrich == nil {
		g.releaseEnrich = make(map[string]graph_store.ReleaseEnrichment, len(rows))
	}
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.releaseEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteReleases 内存实现：版本发布信息批量删除接口
// 根据节点ID列表，批量删除对应代码版本发布数据
func (g *Graph) DeleteReleases(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.releaseEnrich, id)
		}
	}
	return nil
}

// ReleaseRows 查询版本发布信息；传入空仓库前缀则返回全仓库数据
func (g *Graph) ReleaseRows(repoPrefix string) []graph_store.ReleaseEnrichment {
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	out := make([]graph_store.ReleaseEnrichment, 0, len(g.releaseEnrich))
	for _, r := range g.releaseEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
