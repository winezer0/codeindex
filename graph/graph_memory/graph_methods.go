package graph_memory

import (
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// New 创建一个全新的空内存图谱实例
func New() *Graph {
	g := &Graph{}
	// 初始化所有数据分片
	for i := range g.shards {
		g.shards[i] = newShard()
	}
	return g
}

// ResolveMutex 获取图谱全局解析互斥锁
// 解析器通过该锁保证解析阶段串行执行，避免并发冲突
// 同一图谱实例衍生的所有解析器，共用这一把全局锁
func (g *Graph) ResolveMutex() *sync.Mutex {
	return &g.resolveMu
}

// AddNode 向图结构插入或更新单个节点，并同步维护所有二级索引
// 幂等性：重复传入相同ID节点会直接覆盖原有数据，不会产生重复记录
// 节点文件路径/名称/仓库标识发生变更时，会在分片锁保护下原子迁移索引数据
func (g *Graph) AddNode(n *basetypes.Node) {
	s := g.shardFor(n.ID)
	s.mu.Lock()
	g.addNodeLocked(s, n)
	s.mu.Unlock()
}

// addNodeLocked AddNode 核心实现逻辑
// 调用前提：外部必须已持有当前分片的写锁
// 主要供 AddBatch 批量接口复用，批量操作时合并锁竞争，提升吞吐
func (g *Graph) addNodeLocked(s *shard, n *basetypes.Node) {
	prev, hadPrev := s.nodes[n.ID]
	// Subtract the previous size/count before overwriting; the new
	// node's contribution is re-added after the RepoPrefix-preservation
	// logic below has settled on the final prefix.
	if hadPrev {
		s.repoNodeRemove(prev)
	}
	s.nodes[n.ID] = n

	if hadPrev {
		if prev.FilePath != n.FilePath {
			removeNodeFromBucket(s.byFile, s.byFileIdx, prev.FilePath, n.ID)
		}
		if prev.Name != n.Name {
			removeNodeFromBucket(s.byName, s.byNameIdx, prev.Name, n.ID)
		}
		if prev.QualName != n.QualName && prev.QualName != "" {
			// byQual is a 1:1 index, not a slice — only delete when
			// the stored entry still points at this node ID (a
			// different node may have since taken the slot).
			if cur, ok := s.byQual[prev.QualName]; ok && cur.ID == n.ID {
				delete(s.byQual, prev.QualName)
			}
		}
		if prev.RepoPrefix != n.RepoPrefix && prev.RepoPrefix != "" {
			// Preserve a previously-set RepoPrefix rather than letting
			// an empty-prefix re-add silently strip the node out of its
			// byRepo bucket. The downgrade-to-empty case has no
			// legitimate caller (contract nodes use distinct IDs that
			// never collide with symbol IDs; the parse and IncrementalReindex
			// paths route through applyRepoPrefix which always stamps
			// the active idx.repoPrefix on the new node) and previously
			// caused per-repo `byRepo[prefix]` to drain mid-warmup,
			// breaking RepoStats / RepoMemoryEstimate / GetRepoNodes.
			// Restore the old prefix on the new node so the bucket
			// stays populated. The legitimate RepoPrefix-change case
			// (snapshot prefix → new prefix because config moved) still
			// works because n.RepoPrefix is non-empty there.
			if n.RepoPrefix == "" {
				n.RepoPrefix = prev.RepoPrefix
			} else {
				removeNodeFromBucket(s.byRepo, s.byRepoIdx, prev.RepoPrefix, n.ID)
			}
		}
	}

	addNodeToBucket(s.byFile, s.byFileIdx, n.FilePath, n.ID, n)
	addNodeToBucket(s.byName, s.byNameIdx, n.Name, n.ID, n)
	if n.QualName != "" {
		s.byQual[n.QualName] = n
	}
	if n.RepoPrefix != "" {
		addNodeToBucket(s.byRepo, s.byRepoIdx, n.RepoPrefix, n.ID, n)
	}
	s.repoNodeAdd(n)
}

// AddBatch 批量插入节点与边，按分片分组执行，每个分片全程只加一次写锁
// 优化点：将逐条 AddNode/AddEdge 高频加锁，改为按分片加锁，大幅降低锁竞争
// 背景：冷启动解析时大量协程阻塞在锁竞争，批量方案提升整体吞吐
// 注意：跨分片边存在短暂时序差：源分片出边优先写入，目标分片入边稍晚写入
// warmup 阶段有全局解析锁，业务侧无需依赖跨分片边强原子一致性
func (g *Graph) AddBatch(nodes []*basetypes.Node, edges []*basetypes.Edge) {
	if len(nodes) == 0 && len(edges) == 0 {
		return
	}
	var nodesByShard [numShards][]*basetypes.Node
	var outEdgesByShard [numShards][]*basetypes.Edge
	var inEdgesByShard [numShards][]*basetypes.Edge
	for _, n := range nodes {
		if n == nil || n.ID == "" {
			continue
		}
		i := shardIdx(n.ID)
		nodesByShard[i] = append(nodesByShard[i], n)
	}
	for _, e := range edges {
		if e == nil {
			continue
		}
		outEdgesByShard[shardIdx(e.From)] = append(outEdgesByShard[shardIdx(e.From)], e)
		inEdgesByShard[shardIdx(e.To)] = append(inEdgesByShard[shardIdx(e.To)], e)
	}

	for i := range numShards {
		if len(nodesByShard[i]) == 0 && len(outEdgesByShard[i]) == 0 && len(inEdgesByShard[i]) == 0 {
			continue
		}
		s := g.shards[i]
		s.mu.Lock()
		for _, n := range nodesByShard[i] {
			g.addNodeLocked(s, n)
		}
		// Out-side writes own the "was this a new insert?" signal that
		// drives the per-repo edge counter and the "did Origin change?"
		// signal that drives the identity-revision counter — the in-side
		// write is bookkeeping only and charges neither (mirrors
		// AddEdge's behaviour).
		for _, e := range outEdgesByShard[i] {
			inserted, originChanged := addEdgeToBucket(s.outEdges, s.outEdgeKeys, s.outEdgeIdx, e.From, e)
			if originChanged {
				g.edgeIdentityRevisions.Add(1)
			}
			if inserted {
				g.edgeMutGen.Add(1)
				var srcRepo string
				if src, ok := s.nodes[e.From]; ok && src != nil {
					srcRepo = src.RepoPrefix
				}
				s.repoEdgeAdd(srcRepo, e)
			}
		}
		for _, e := range inEdgesByShard[i] {
			addEdgeToBucket(s.inEdges, s.inEdgeKeys, s.inEdgeIdx, e.To, e)
		}
		s.mu.Unlock()
	}
}

// AddEdge 向图结构插入或更新一条有向边
// 同时锁定「源节点分片」+「目标节点分片」，保证出边、入边数据一致性
// 幂等性：相同(源、目标、类型、文件、行号)的边会原地覆盖，更新元数据，不产生重复边
// 解决重启后重复建边的 Bug
func (g *Graph) AddEdge(e *basetypes.Edge) {
	unlock := g.lockTwoWrite(e.From, e.To)
	defer unlock()
	sFrom := g.shardFor(e.From)
	sTo := g.shardFor(e.To)
	// Only charge the source-repo counter on a brand-new insert.
	// Idempotent re-adds (same edgeKey) replace the slot in place and
	// would otherwise double-count. addEdgeToBucket reports inserted ==
	// true only when it actually appended. The out-side write owns both
	// signals: the new-insert flag (per-repo counter) and the origin-
	// changed flag (identity-revision counter). The in-side write is
	// bookkeeping only — charging either counter there would double it.
	inserted, originChanged := addEdgeToBucket(sFrom.outEdges, sFrom.outEdgeKeys, sFrom.outEdgeIdx, e.From, e)
	addEdgeToBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, e.To, e)
	if originChanged {
		// A re-add with the same logical key but an upgraded Origin:
		// the old identity is retired, a new one created.
		g.edgeIdentityRevisions.Add(1)
	}
	if inserted {
		g.edgeMutGen.Add(1)
		var srcRepo string
		if src, ok := sFrom.nodes[e.From]; ok && src != nil {
			srcRepo = src.RepoPrefix
		}
		sFrom.repoEdgeAdd(srcRepo, e)
	}
}

// shardFor 根据节点/边ID获取其所属分片实例
func (g *Graph) shardFor(id string) *shard {
	return g.shards[shardIdx(id)]
}

// GetNode 根据节点ID查询节点，不存在则返回 nil
func (g *Graph) GetNode(id string) *basetypes.Node {
	s := g.shardFor(id)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nodes[id]
}

// NodeCount 统计全图谱节点总数
func (g *Graph) NodeCount() int {
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		total += len(s.nodes)
		s.mu.RUnlock()
	}
	return total
}

// EdgeCount 统计全图谱出边总数
func (g *Graph) EdgeCount() int {
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		for _, edges := range s.outEdges {
			total += len(edges)
		}
		s.mu.RUnlock()
	}
	return total
}

// AllNodes 获取所有节点的快照
// 对全部分片加读锁，保证整体数据视图一致性
// 适用于需要完整、稳定节点集合的场景：数据快照、契约提取等
func (g *Graph) AllNodes() []*basetypes.Node {
	g.lockAllRead()
	defer g.unlockAllRead()
	total := 0
	for _, s := range g.shards {
		total += len(s.nodes)
	}
	out := make([]*basetypes.Node, 0, total)
	for _, s := range g.shards {
		for _, n := range s.nodes {
			out = append(out, n)
		}
	}
	return out
}

// AllEdges 获取全图谱所有出边的快照，内置缓存机制
// 缓存由版本计数器 edgeMutGen 管控：无增删改操作时，直接复用缓存切片
// 边发生变更则版本号递增，下次调用重新构建快照并更新缓存
//
// 性能背景：千万级边量场景下，单次快照约占用 32MB；冷启动分析阶段原逻辑会多次重复分配，
// 造成大量堆内存开销，缓存优化后每个版本仅分配一次内存。
//
// 调用方约束：返回切片必须视为只读，修改切片元素会引发并发竞态；
// 底层 Edge 实例与图谱共享，允许被 ReindexEdge、SetEdgeProvenance 修改，读取方会实时感知变更。
func (g *Graph) AllEdges() []*basetypes.Edge {
	curGen := g.edgeMutGen.Load()
	g.allEdgesCacheMu.Lock()
	defer g.allEdgesCacheMu.Unlock()
	if g.allEdgesCache != nil && g.allEdgesCacheGen == curGen {
		return g.allEdgesCache
	}

	g.lockAllRead()
	// Pre-size from the per-shard outEdges entry counts. EdgeCount
	// would re-lock; just sum inline while holding the locks.
	total := 0
	for _, s := range g.shards {
		for _, edges := range s.outEdges {
			total += len(edges)
		}
	}
	out := make([]*basetypes.Edge, 0, total)
	for _, s := range g.shards {
		for _, edges := range s.outEdges {
			out = append(out, edges...)
		}
	}
	g.unlockAllRead()

	g.allEdgesCache = out
	g.allEdgesCacheGen = curGen
	return out
}

// Stats 按节点类型、编程语言统计图谱汇总指标，返回整体统计数据
func (g *Graph) Stats() graph_store.GraphStats {
	g.lockAllRead()
	defer g.unlockAllRead()

	byKind := make(map[string]int)
	byLang := make(map[string]int)
	totalNodes := 0
	for _, s := range g.shards {
		for _, n := range s.nodes {
			// Cross-daemon proxy-edge nodes stand in for symbols a
			// remote daemon owns; they are never counted in local
			// stats. Inert until edge-minting is enabled.
			if n.IsProxyNode() {
				continue
			}
			totalNodes++
			byKind[string(n.Kind)]++
			if n.Language != "" {
				byLang[n.Language]++
			}
		}
	}

	edgeCount := 0
	for _, s := range g.shards {
		for _, edges := range s.outEdges {
			edgeCount += len(edges)
		}
	}

	return graph_store.GraphStats{
		TotalNodes: totalNodes,
		TotalEdges: edgeCount,
		ByKind:     byKind,
		ByLanguage: byLang,
	}
}
