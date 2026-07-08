package graph_memory

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// EdgesWithUnresolvedTarget 迭代所有目标节点未解析的边
// 筛选目标地址带有 unresolved:: 前缀的边，是解析器用于筛选待处理边的核心方法
// 内存实现：遍历全量边并做前缀匹配；磁盘后端会依托目标索引做区间扫描优化性能
func (g *Graph) EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, e := range g.AllEdges() {
			if e == nil {
				continue
			}
			// IsUnresolvedTarget matches both the bare `unresolved::<name>`
			// form and the multi-repo `<repoPrefix>::unresolved::<name>`
			// form that the disk backend's bulk-load rewrite produces. A bare
			// HasPrefix check silently skipped every prefixed stub, so the
			// Go resolver never got a second pass at multi-repo edges.
			if !basetypes.IsUnresolvedTarget(e.To) {
				continue
			}
			if !yield(e) {
				return
			}
		}
	}
}

// DrainEdges 迭代输出所有边，并逐分片释放图谱内部边存储
// 语义与 DrainNodes 一致，仅用于持久化交接场景，不建议普通查询使用
func (g *Graph) DrainEdges() iter.Seq[*basetypes.Edge] {
	// Invalidate the AllEdges cache so any subsequent caller doesn't
	// see drained-shard zombies. The cache holds direct *Edge slice
	// references that DrainEdges is about to start freeing.
	g.allEdgesCacheMu.Lock()
	g.allEdgesCache = nil
	g.allEdgesCacheGen = 0
	g.allEdgesCacheMu.Unlock()
	return func(yield func(*basetypes.Edge) bool) {
		for _, s := range g.shards {
			s.mu.Lock()
			outEdges := s.outEdges
			s.outEdges = map[string][]*basetypes.Edge{}
			s.inEdges = map[string][]*basetypes.Edge{}
			s.outEdgeIdx = map[string]map[basetypes.EdgeHash]int{}
			s.inEdgeIdx = map[string]map[basetypes.EdgeHash]int{}
			s.outEdgeKeys = map[string][]basetypes.EdgeHash{}
			s.inEdgeKeys = map[string][]basetypes.EdgeHash{}
			s.mu.Unlock()
			for _, edges := range outEdges {
				for _, e := range edges {
					if !yield(e) {
						return
					}
				}
			}
		}
	}
}

// GetOutEdges 返回节点的出边
func (g *Graph) GetOutEdges(nodeID string) []*basetypes.Edge {
	s := g.shardFor(nodeID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.outEdges[nodeID]
	out := make([]*basetypes.Edge, len(src))
	copy(out, src)
	return out
}

// GetInEdges 返回节点的入边
func (g *Graph) GetInEdges(nodeID string) []*basetypes.Edge {
	s := g.shardFor(nodeID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.inEdges[nodeID]
	out := make([]*basetypes.Edge, len(src))
	copy(out, src)
	return out
}

// GetOutEdgesByNodeIDs 批量查询节点出边，返回「节点ID → 对应出边列表」映射
// 内存实现基于单次节点查边接口循环封装，开销与调用方手写循环基本一致；
// 该批量接口主要为磁盘存储后端设计，可将 N 次单点查询合并为一次批量查询，大幅优化IO
// 输入为空切片直接返回 nil；自动剔除重复节点ID；不存在的节点不会出现在返回结果中
func (g *Graph) GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := out[id]; ok {
			continue
		}
		out[id] = g.GetOutEdges(id)
	}
	return out
}

// GetInEdgesByNodeIDs 批量查询节点入边，是 GetOutEdgesByNodeIDs 的对等接口
// 接口规则与使用约定同 GetOutEdgesByNodeIDs
func (g *Graph) GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := out[id]; ok {
			continue
		}
		out[id] = g.GetInEdges(id)
	}
	return out
}

// evictEdgesLocked 是 EvictFile 与 EvictRepo 共用的边移除核心逻辑
// 调用方必须持有所有分片的写锁
//
// 对每个被驱逐节点，会移除其出边与入边记录
// 为清理未被驱逐端点的反向索引，采用「swap-with-last」算法（交换末尾删除）
// 每个边的删除开销为 O(1)，远优于旧实现 O(slice-size) 的全量过滤扫描
func (g *Graph) evictEdgesLocked(evictedIDs map[string]string) int {
	removed := 0
	defer func() {
		if removed > 0 {
			g.edgeMutGen.Add(1)
		}
	}()

	// Phase 1: remove outgoing edges from every evicted node. Use the
	// parallel outEdgeKeys slice to look up each entry's insertion-time
	// edgeKey rather than recomputing keyOf — the latter races with
	// resolver-driven Edge.To mutations elsewhere in the graph and
	// can yield a key that doesn't match the inEdges sidecar.
	for id, srcRepo := range evictedIDs {
		s := g.shardFor(id)
		edges := s.outEdges[id]
		keys := s.outEdgeKeys[id]
		removed += len(edges)
		for i, e := range edges {
			s.repoEdgeRemove(srcRepo, e)
			if _, evicted := evictedIDs[e.To]; !evicted {
				sTo := g.shardFor(e.To)
				removeEdgeFromBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, e.To, keys[i])
			}
		}
		delete(s.outEdges, id)
		delete(s.outEdgeKeys, id)
		delete(s.outEdgeIdx, id)
	}

	// Phase 2: remove incoming edges to every evicted node (from
	// non-evicted sources — same-direction edges were already handled
	// in phase 1 and counted). Each surviving source's repo is read
	// from its live node — sFrom.nodes[e.From] is still present in
	// this phase because that source wasn't evicted.
	for id := range evictedIDs {
		s := g.shardFor(id)
		edges := s.inEdges[id]
		keys := s.inEdgeKeys[id]
		for i, e := range edges {
			if _, evicted := evictedIDs[e.From]; !evicted {
				removed++
				sFrom := g.shardFor(e.From)
				var srcRepo string
				if src, ok := sFrom.nodes[e.From]; ok && src != nil {
					srcRepo = src.RepoPrefix
				}
				removeEdgeFromBucket(sFrom.outEdges, sFrom.outEdgeKeys, sFrom.outEdgeIdx, e.From, keys[i])
				sFrom.repoEdgeRemove(srcRepo, e)
			}
		}
		delete(s.inEdges, id)
		delete(s.inEdgeKeys, id)
		delete(s.inEdgeIdx, id)
	}

	return removed
}

// StructuralParentEdges 查询结构继承/组合关系边（内存参考实现）
// 全量遍历所有边，仅保留继承、实现、组合三类关系边，
// 同时要求边两端节点均为类型或接口节点
//
// 图谱无数据或无符合条件的边时，统一返回 nil
func (g *Graph) StructuralParentEdges() []graph_store.StructuralParentEdgeRow {
	var out []graph_store.StructuralParentEdgeRow
	// 遍历全量边集合
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		// 只放行：继承、实现、组合三种结构关系边
		switch e.Kind {
		case basetypes.EdgeExtends, basetypes.EdgeImplements, basetypes.EdgeComposes:
		default:
			continue
		}
		// 读取边的源节点与目标节点
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		// 两端节点必须是类型或接口
		if from.Kind != basetypes.KindType && from.Kind != basetypes.KindInterface {
			continue
		}
		if to.Kind != basetypes.KindType && to.Kind != basetypes.KindInterface {
			continue
		}
		// 组装结果行
		out = append(out, graph_store.StructuralParentEdgeRow{
			FromID:   from.ID,
			ToID:     to.ID,
			FromKind: from.Kind,
			ToKind:   to.Kind,
			Origin:   e.Origin,
		})
	}
	return out
}

// VerifyEdgeIdentities 校验所有边的身份一致性
// 遍历全部边，校验源节点出边、目标节点入边指向同一个 *Edge 实例，保证二者身份哈希完全一致
// 正常场景下 addEdgeToBucket 会在两个容器存入同一份指针，数据必然一致；
// 若出现不一致，说明代码克隆边对象后直接修改 Origin，且仅更新了单侧邻接表，造成两边溯源信息矛盾
// 全部校验通过返回 nil；发现第一条异常边时立即返回包含错误信息的异常对象
// 该方法用于测试校验，确保所有溯源修改都严格走 SetEdgeProvenance 统一入口，杜绝私下篡改
func (g *Graph) VerifyEdgeIdentities() error {
	g.lockAllRead()
	defer g.unlockAllRead()
	for _, s := range g.shards {
		for _, edges := range s.outEdges {
			for _, e := range edges {
				if e == nil {
					continue
				}
				want := e.IdentityHash()
				sTo := g.shardFor(e.To)
				found := false
				for _, in := range sTo.inEdges[e.To] {
					if in == e {
						if in.IdentityHash() != want {
							return &edgeIdentityError{edge: e, reason: "inEdges pointer disagrees on identity hash"}
						}
						found = true
						break
					}
				}
				if !found {
					return &edgeIdentityError{edge: e, reason: "outEdges edge missing from target inEdges bucket"}
				}
			}
		}
	}
	return nil
}
