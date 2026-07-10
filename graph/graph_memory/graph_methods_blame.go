package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetBlame 内存实现：代码责任人信息批量写入接口
func (g *Graph) BulkSetBlame(pkgName string, rows []graph_store.BlameEnrichment) error {
	if len(rows) == 0 {
		return nil
	}
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	if g.blameEnrich == nil {
		g.blameEnrich = make(map[string]graph_store.BlameEnrichment, len(rows))
	}
	for _, r := range rows {
		r.PkgName = pkgName
		g.blameEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteBlame 内存实现：代码责任人信息批量删除接口
func (g *Graph) DeleteBlame(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.blameEnrich, id)
		}
	}
	return nil
}

// BlameRows 查询代码责任人信息；传入空仓库前缀将返回全仓库数据
func (g *Graph) BlameRows(pkgName string) []graph_store.BlameEnrichment {
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	out := make([]graph_store.BlameEnrichment, 0, len(g.blameEnrich))
	for _, r := range g.blameEnrich {
		if pkgName != "" && r.PkgName != pkgName {
			continue
		}
		out = append(out, r)
	}
	return out
}
