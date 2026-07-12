package graph_memory

import (
	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GetRepoNodes 获取指定仓库前缀下的所有节点
// 每个分片都维护了按仓库分组的节点切片，本方法聚合全部分片数据后返回
func (g *Graph) GetRepoNodes(repoPrefix string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, s := range g.shards {
		s.mu.RLock()
		if src := s.byRepo[repoPrefix]; len(src) > 0 {
			out = append(out, src...)
		}
		s.mu.RUnlock()
	}
	return out
}

// GetRepoEdges 获取源节点归属指定仓库的所有边
// 内存侧实现存储层接口逻辑：直接遍历分片内仓库分组节点，拼接其出边
// 避免逐个节点调用取边接口产生切片拷贝，性能与原有遍历逻辑持平
// 空仓库前缀直接返回 nil，调用方应改用 AllEdges 获取全量边
func (g *Graph) GetRepoEdges(repoPrefix string) []*basetypes.Edge {
	if repoPrefix == "" {
		return nil
	}
	var out []*basetypes.Edge
	for _, s := range g.shards {
		s.mu.RLock()
		for _, n := range s.byRepo[repoPrefix] {
			if src := s.outEdges[n.ID]; len(src) > 0 {
				out = append(out, src...)
			}
		}
		s.mu.RUnlock()
	}
	return out
}

// EvictRepo 驱逐指定仓库：删除该仓库所有节点，以及所有关联这些节点的边
// 返回本次删除的节点总数、边总数
func (g *Graph) EvictRepo(repoPrefix string) (nodesRemoved, edgesRemoved int) {
	g.lockAllWrite()
	defer g.unlockAllWrite()

	var nodes []*basetypes.Node
	for _, s := range g.shards {
		nodes = append(nodes, s.byRepo[repoPrefix]...)
	}
	if len(nodes) == 0 {
		return 0, 0
	}
	evictedIDs := make(map[string]string, len(nodes))
	for _, n := range nodes {
		evictedIDs[n.ID] = repoPrefix
	}

	for _, n := range nodes {
		s := g.shardFor(n.ID)
		s.repoNodeRemove(n)
		delete(s.nodes, n.ID)
		if n.QualName != "" {
			if cur, ok := s.byQual[n.QualName]; ok && cur.ID == n.ID {
				delete(s.byQual, n.QualName)
			}
		}
		removeNodeFromBucket(s.byName, s.byNameIdx, n.Name, n.ID)
		removeNodeFromBucket(s.byFile, s.byFileIdx, n.FilePath, n.ID)
		removeNodeFromBucket(s.byRepo, s.byRepoIdx, repoPrefix, n.ID)
	}
	nodesRemoved = len(nodes)

	edgesRemoved = g.evictEdgesLocked(evictedIDs)
	return nodesRemoved, edgesRemoved
}

// RepoStats 按仓库维度统计节点、边等指标，返回各仓库的统计数据
func (g *Graph) RepoStats() map[string]graph_store.GraphStats {
	g.lockAllRead()
	defer g.unlockAllRead()

	// Aggregate byRepo across shards first.
	repoNodes := make(map[string][]*basetypes.Node)
	for _, s := range g.shards {
		for prefix, nodes := range s.byRepo {
			repoNodes[prefix] = append(repoNodes[prefix], nodes...)
		}
	}

	stats := make(map[string]graph_store.GraphStats, len(repoNodes))
	repoByKind := make(map[string]map[string]int)
	repoByLang := make(map[string]map[string]int)
	repoNodeCount := make(map[string]int)
	for prefix, nodes := range repoNodes {
		repoNodeCount[prefix] = len(nodes)
		byKind := make(map[string]int)
		byLang := make(map[string]int)
		for _, n := range nodes {
			byKind[string(n.Kind)]++
			if n.Language != "" {
				byLang[n.Language]++
			}
		}
		repoByKind[prefix] = byKind
		repoByLang[prefix] = byLang
	}

	// Count edges per repo by the From node's repo. Need to look up the
	// From node in whichever shard owns it.
	repoEdgeCount := make(map[string]int)
		for _, s := range g.shards {
			for _, edges := range s.outEdges {
				for _, e := range edges {
					fromShard := g.shardFor(e.From)
					if fromNode, ok := fromShard.nodes[e.From]; ok && fromNode.RepoPrefix != "" {
						repoEdgeCount[fromNode.RepoPrefix]++
					}
				}
			}
		}

	for prefix := range repoNodes {
		stats[prefix] = graph_store.GraphStats{
			TotalNodes: repoNodeCount[prefix],
			TotalEdges: repoEdgeCount[prefix],
			ByKind:     repoByKind[prefix],
			ByLanguage: repoByLang[prefix],
		}
	}

	return stats
}

// RepoMemoryEstimate 估算指定仓库的内存占用
// 累加各分片实时维护的计数器（由增删节点、边、文件/仓库驱逐等操作实时更新）
// 时间复杂度为 O(分片数)，替代了以往遍历全量节点与边的高开销实现
// 背景：守护进程状态查询会逐个仓库调用该接口；在488个仓库、190万条边的图谱环境中，
// 旧版全量遍历实现是服务预热阶段写锁竞争最严重的单点瓶颈
func (g *Graph) RepoMemoryEstimate(repoPrefix string) estimate.RepoMemoryEstimate {
	g.lockAllRead()
	defer g.unlockAllRead()

	var est estimate.RepoMemoryEstimate
	for _, s := range g.shards {
		est.NodeBytes += s.repoNodeBytes[repoPrefix]
		est.NodeCount += s.repoNodeCount[repoPrefix]
		est.EdgeBytes += s.repoEdgeBytes[repoPrefix]
		est.EdgeCount += s.repoEdgeCount[repoPrefix]
	}
	return est
}

// AllRepoMemoryEstimates 批量获取所有仓库的内存占用估算数据
// 单次遍历全部分片、仅加一轮读锁完成汇总
// 若业务需要循环查询多个仓库（如守护进程状态巡检），优先使用本批量接口，而非逐个调用单仓库查询接口
func (g *Graph) AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate {
	g.lockAllRead()
	defer g.unlockAllRead()

	out := make(map[string]estimate.RepoMemoryEstimate)
	for _, s := range g.shards {
		for prefix, bytes := range s.repoNodeBytes {
			est := out[prefix]
			est.NodeBytes += bytes
			est.NodeCount += s.repoNodeCount[prefix]
			out[prefix] = est
		}
		for prefix, bytes := range s.repoEdgeBytes {
			est := out[prefix]
			est.EdgeBytes += bytes
			est.EdgeCount += s.repoEdgeCount[prefix]
			out[prefix] = est
		}
	}
	return out
}

// RepoPrefixes 返回图中所有唯一仓库前缀的列表。
func (g *Graph) RepoPrefixes() []string {
	seen := make(map[string]struct{})
	for _, s := range g.shards {
		s.mu.RLock()
		for prefix := range s.byRepo {
			seen[prefix] = struct{}{}
		}
		s.mu.RUnlock()
	}
	prefixes := make([]string, 0, len(seen))
	for prefix := range seen {
		prefixes = append(prefixes, prefix)
	}
	return prefixes
}
