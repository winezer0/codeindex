package graph_memory

import (
	"iter"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// NodesByKind 按节点类型迭代查询所有匹配节点
// 语义与实现开销和 EdgesByKind 保持一致，内存端采用全量遍历过滤
func (g *Graph) NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, n := range g.AllNodes() {
			if n == nil || n.Kind != kind {
				continue
			}
			if !yield(n) {
				return
			}
		}
	}
}

// GetNodesByIDs 根据节点ID列表批量查询节点
// 内存端循环调用单ID查询方法，性能与业务层手写遍历一致，无额外并发优势
// 该批量接口主要服务磁盘存储后端，可将多次单条查询合并为一次查询，大幅减少IO与查询次数
func (g *Graph) GetNodesByIDs(ids []string) map[string]*basetypes.Node {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]*basetypes.Node, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := out[id]; ok {
			continue
		}
		if n := g.GetNode(id); n != nil {
			out[id] = n
		}
	}
	return out
}

// FindNodesByNames 按名称批量查询节点，为 FindNodesByName 的批量版本
func (g *Graph) FindNodesByNames(names []string) map[string][]*basetypes.Node {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string][]*basetypes.Node, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := out[name]; ok {
			continue
		}
		matches := g.FindNodesByName(name)
		if len(matches) > 0 {
			out[name] = matches
		}
	}
	return out
}

// NodeDegreeByKinds 内存版实现：按节点类型批量统计节点入度、出度
// 遍历指定类型节点并读取每条节点的入边、出边数量；磁盘后端会基于类型过滤直接聚合统计
// 避免传统方案批量传入节点ID查询的低效方式
func (g *Graph) NodeDegreeByKinds(kinds []basetypes.NodeKind, pathPrefix string) []graph_store.NodeDegreeRow {
	if len(kinds) == 0 {
		return nil
	}
	pool := g.NodesByKinds(kinds)
	out := make([]graph_store.NodeDegreeRow, 0, len(pool))
	for _, n := range pool {
		if n == nil {
			continue
		}
		if pathPrefix != "" && !strings.HasPrefix(n.FilePath, pathPrefix) {
			continue
		}
		out = append(out, graph_store.NodeDegreeRow{
			NodeID:   n.ID,
			InCount:  len(g.GetInEdges(n.ID)),
			OutCount: len(g.GetOutEdges(n.ID)),
		})
	}
	return out
}

// NodeFanCounts 内存实现：节点扇入、扇出数量批量统计
// 根据节点ID列表，按指定边类型分别统计每个节点的入边总数(扇入)、出边总数(扇出)
// 内存端基于现有节点出入边容器遍历计算；磁盘后端会优化为单次定向查询，避免全量边加载
func (g *Graph) NodeFanCounts(ids []string, fanInKinds []basetypes.EdgeKind, fanOutKinds []basetypes.EdgeKind) []graph_store.NodeFanRow {
	if len(ids) == 0 {
		return nil
	}
	inSet := make(map[basetypes.EdgeKind]struct{}, len(fanInKinds))
	for _, k := range fanInKinds {
		inSet[k] = struct{}{}
	}
	outSet := make(map[basetypes.EdgeKind]struct{}, len(fanOutKinds))
	for _, k := range fanOutKinds {
		outSet[k] = struct{}{}
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]graph_store.NodeFanRow, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if g.GetNode(id) == nil {
			continue
		}
		row := graph_store.NodeFanRow{NodeID: id}
		if len(inSet) > 0 {
			for _, e := range g.GetInEdges(id) {
				if e == nil {
					continue
				}
				if _, ok := inSet[e.Kind]; ok {
					row.FanIn++
				}
			}
		}
		if len(outSet) > 0 {
			for _, e := range g.GetOutEdges(id) {
				if e == nil {
					continue
				}
				if _, ok := outSet[e.Kind]; ok {
					row.FanOut++
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// NodeIDsByKinds 内存实现：按节点类型批量查询节点ID列表
// 单次遍历全量节点，结合类型集合过滤，仅返回节点ID，不携带完整节点对象
// 磁盘后端优势在于仅投影ID字段，减少数据传输与内存占用
// 自动对输入类型去重，避免重复遍历与冗余结果
func (g *Graph) NodeIDsByKinds(kinds []basetypes.NodeKind) []string {
	if len(kinds) == 0 {
		return nil
	}
	seen := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		seen[k] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	var out []string
	for _, n := range g.AllNodes() {
		if n == nil {
			continue
		}
		if _, ok := seen[n.Kind]; !ok {
			continue
		}
		out = append(out, n.ID)
	}
	return out
}

// NodeDegreeCounts 内存实现：批量统计节点度数
// 遍历指定节点ID列表，统计节点总入边、总出边数量，同时支持按边类型筛选统计使用类入边数量
// 自动过滤不存在的节点，行为与磁盘后端查询逻辑保持一致
func (g *Graph) NodeDegreeCounts(ids []string, usageKinds []basetypes.EdgeKind) []graph_store.NodeDegreeRow {
	if len(ids) == 0 {
		return nil
	}
	usage := make(map[basetypes.EdgeKind]struct{}, len(usageKinds))
	for _, k := range usageKinds {
		usage[k] = struct{}{}
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]graph_store.NodeDegreeRow, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		// Skip unknown ids — the disk backend's WHERE n.id IN $ids
		// clause naturally drops them; mirror that here so both
		// backends return the same row count.
		if g.GetNode(id) == nil {
			continue
		}
		in := g.GetInEdges(id)
		row := graph_store.NodeDegreeRow{
			NodeID:   id,
			InCount:  len(in),
			OutCount: len(g.GetOutEdges(id)),
		}
		if len(usage) > 0 {
			for _, e := range in {
				if e == nil {
					continue
				}
				if _, ok := usage[e.Kind]; ok {
					row.UsageInCount++
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// GetNodeByQualName 根据全限定名查询节点，未找到则返回 nil
// 全限定名索引按分片划分，每个分片仅维护自身节点的索引，因此需要遍历所有分片查找
func (g *Graph) GetNodeByQualName(qualName string) *basetypes.Node {
	for _, s := range g.shards {
		s.mu.RLock()
		if n, ok := s.byQual[qualName]; ok {
			s.mu.RUnlock()
			return n
		}
		s.mu.RUnlock()
	}
	return nil
}
