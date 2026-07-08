package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// CommunityCrossingsByKind 内存实现：按边类型统计跨社区关联次数
// 全量遍历边并结合类型过滤，在代码层判断节点所属社区是否不同，统计跨社区连接
// 与原有热点分析的遍历逻辑保持一致；磁盘后端可在存储层完成过滤与聚合
// 边类型列表或节点-社区映射为空时返回 nil；无有效跨社区连接也返回 nil，统一前后端行为
func (g *Graph) CommunityCrossingsByKind(kinds []basetypes.EdgeKind, nodeToComm map[string]string) map[string]int {
	if len(kinds) == 0 || len(nodeToComm) == 0 {
		return nil
	}
	set := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		set[k] = struct{}{}
	}
	if len(set) == 0 {
		return nil
	}
	out := make(map[string]int)
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		if _, ok := set[e.Kind]; !ok {
			continue
		}
		from := nodeToComm[e.From]
		to := nodeToComm[e.To]
		if from == "" || to == "" || from == to {
			continue
		}
		out[e.From]++
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CrossRepoEdgeCounts 内存实现：跨仓库边数量统计
// 遍历四类跨仓库边，按「边类型、源仓库、目标仓库」分组汇总计数
// 内存端采用全量遍历分组统计；磁盘后端可合并为单条聚合查询优化性能
// 图谱中无跨仓库边时返回 nil，避免空切片分配，统一前后端行为
func (g *Graph) CrossRepoEdgeCounts() []graph_store.CrossRepoEdgeRow {
	// 定义分组聚合的复合键：边类型、源仓库、目标仓库
	type key struct {
		kind     basetypes.EdgeKind
		fromRepo string
		toRepo   string
	}
	counts := map[key]int{}
	for _, k := range []basetypes.EdgeKind{
		basetypes.EdgeCrossRepoCalls,
		basetypes.EdgeCrossRepoImplements,
		basetypes.EdgeCrossRepoExtends,
	} {
		for e := range g.EdgesByKind(k) {
			if e == nil {
				continue
			}
			from := g.GetNode(e.From)
			to := g.GetNode(e.To)
			if from == nil || to == nil {
				continue
			}
			counts[key{kind: e.Kind, fromRepo: from.RepoPrefix, toRepo: to.RepoPrefix}]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	out := make([]graph_store.CrossRepoEdgeRow, 0, len(counts))
	for k, c := range counts {
		out = append(out, graph_store.CrossRepoEdgeRow{
			Kind: k.kind, FromRepo: k.fromRepo, ToRepo: k.toRepo, Count: c,
		})
	}
	return out
}

// CrossRepoCandidates 跨仓库关联边查询（内存参考实现）
// 全量遍历所有边，按指定边类型过滤，并筛选出两端归属不同仓库的关联关系
// 返回每条符合条件的边、以及两端节点对应的仓库前缀
//
// 规则约定：传入空边类型列表直接返回空，与磁盘后端行为保持一致；
// 单仓库图谱、或节点无仓库前缀的场景，因过滤规则限制不会返回任何数据
func (g *Graph) CrossRepoCandidates(baseKinds []basetypes.EdgeKind) []graph_store.CrossRepoCandidateRow {
	if len(baseKinds) == 0 {
		return nil
	}
	kset := make(map[basetypes.EdgeKind]struct{}, len(baseKinds))
	for _, k := range baseKinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	if len(kset) == 0 {
		return nil
	}
	var out []graph_store.CrossRepoCandidateRow
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		if _, ok := kset[e.Kind]; !ok {
			continue
		}
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		if from.RepoPrefix == "" || to.RepoPrefix == "" {
			continue
		}
		if from.RepoPrefix == to.RepoPrefix {
			continue
		}
		out = append(out, graph_store.CrossRepoCandidateRow{
			Edge:     e,
			FromRepo: from.RepoPrefix,
			ToRepo:   to.RepoPrefix,
		})
	}
	return out
}
