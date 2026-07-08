package graph_memory

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// EdgesByKind 按边类型迭代查询所有匹配的边
// 内存实现：先获取全量边再遍历过滤，执行效率等价于传统全量遍历写法
// 磁盘后端会基于专属索引实现扫描，性能更优
func (g *Graph) EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, e := range g.AllEdges() {
			if e == nil || e.Kind != kind {
				continue
			}
			if !yield(e) {
				return
			}
		}
	}
}

// EdgesByKinds 多类型边迭代查询（内存参考实现）
// 单次遍历全量边，结合类型集合做匹配，兼容旧版遍历过滤逻辑
// 磁盘后端会转为 IN 条件查询，避免多次单独查询或全量扫描
// 传入空类型列表则无任何数据返回，与磁盘后端行为保持一致
func (g *Graph) EdgesByKinds(kinds []basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	if len(kinds) == 0 {
		return func(yield func(*basetypes.Edge) bool) {}
	}
	set := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		set[k] = struct{}{}
	}
	if len(set) == 0 {
		return func(yield func(*basetypes.Edge) bool) {}
	}
	return func(yield func(*basetypes.Edge) bool) {
		for _, e := range g.AllEdges() {
			if e == nil {
				continue
			}
			if _, ok := set[e.Kind]; !ok {
				continue
			}
			if !yield(e) {
				return
			}
		}
	}
}

// SetEdgeProvenanceBatch 批量设置边来源信息，为单条设置接口的批量版本
// 内存端逐行执行更新；磁盘后端会合并为单次事务执行，提升写入效率
// 返回实际发生来源变更的边总数，与逐条调用接口的返回结果总和保持一致
func (g *Graph) SetEdgeProvenanceBatch(batch []graph_store.EdgeProvenanceUpdate) int {
	changed := 0
	for _, u := range batch {
		if u.Edge == nil {
			continue
		}
		if g.SetEdgeProvenance(u.Edge, u.NewOrigin) {
			changed++
		}
	}
	return changed
}

// InEdgeCountsByKind 内存实现：按边类型统计节点入边数量
// 遍历指定类型的所有边，按目标节点汇总入边计数；提前对边类型去重避免重复统计
// 内存端采用遍历聚合逻辑，磁盘后端依托索引直接聚合，无需加载全量边数据
func (g *Graph) InEdgeCountsByKind(kinds []basetypes.EdgeKind) map[string]int {
	if len(kinds) == 0 {
		return nil
	}
	seen := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	out := make(map[string]int)
	for _, k := range kinds {
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		for e := range g.EdgesByKind(k) {
			if e == nil {
				continue
			}
			out[e.To]++
		}
	}
	return out
}

// EdgeKindCounts 内存实现：按边类型统计全量边数量
// 单次遍历所有边并按类型汇总计数；磁盘后端可直接使用 GROUP BY 聚合查询优化性能
// 图中无任何边时返回 nil，方便调用方做统一判空处理
func (g *Graph) EdgeKindCounts() map[basetypes.EdgeKind]int {
	out := map[basetypes.EdgeKind]int{}
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		out[e.Kind]++
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SetEdgeProvenance 修改图中已有边的来源标识Origin，这是唯一合法的修改入口
// 逻辑等价于先删除旧边身份、再插入新边身份：Origin 参与身份哈希计算，
// 因此即便边的逻辑主键(源、目标、类型、文件、行号)与存储位置不变，
// 旧的身份依然会被废弃，并生成全新身份。
//
// 方法会分别计算边修改前后的身份哈希：
// 哈希相同时，说明新来源与原有一致，不做任何变更并返回 false；
// 哈希不同则更新边的 Origin 字段，重新计算依赖来源的层级标签，
// 置信度及对应标签由评分生成、不受 Origin 影响，故保留原值。
// 同时全局边身份版本计数器自增，最终返回 true。
//
// 禁止直接修改图内边的 Origin 字段：该方式会绕过版本计数，造成溯源数据异常。
// 所有 Origin 变更必须通过本方法执行，保证变更可通过 EdgeIdentityRevisions 统一观测。
func (g *Graph) SetEdgeProvenance(e *basetypes.Edge, newOrigin string) bool {
	if e == nil {
		return false
	}
	unlock := g.lockTwoWrite(e.From, e.To)
	defer unlock()
	oldIdentity := e.IdentityHash()
	newIdentity := basetypes.HashEdgeIdentity(basetypes.KeyOf(e), newOrigin)
	if oldIdentity == newIdentity {
		return false
	}
	e.Origin = newOrigin
	// Tier is a pure projection of Origin (graph.ResolvedBy). Re-derive
	// it only when it was already populated — an empty Tier is the
	// in-memory default and re-deriving would silently start stamping
	// it. The same *Edge pointer lives in both the out- and in-edge
	// buckets, so this write is visible from every adjacency view.
	if e.Tier != "" {
		e.Tier = basetypes.ResolvedBy(newOrigin)
	}
	g.edgeIdentityRevisions.Add(1)
	return true
}

// RemoveEdge 根据源节点、目标节点、边类型删除指定边
// 找到并成功删除边返回 true；存在多条同(from/to/类型)但文件/行号不同的边时，仅删除遍历到的第一条
func (g *Graph) RemoveEdge(from, to string, kind basetypes.EdgeKind) bool {
	unlock := g.lockTwoWrite(from, to)
	defer unlock()

	sFrom := g.shardFor(from)
	outList := sFrom.outEdges[from]
	outKeys := sFrom.outEdgeKeys[from]
	targetIdx := -1
	for i, e := range outList {
		if e.To == to && e.Kind == kind {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return false
	}

	// Snapshot the edge plus its source-repo before mutating the
	// buckets — once removeEdgeFromBucket swaps the tail in, outList[i]
	// is no longer the edge we're removing.
	removed := outList[targetIdx]
	var srcRepo string
	if src, ok := sFrom.nodes[from]; ok && src != nil {
		srcRepo = src.RepoPrefix
	}

	// Use the stored insertion-time key rather than keyOf(target) so
	// removal is robust against in-flight Edge.To mutations.
	k := outKeys[targetIdx]
	removeEdgeFromBucket(sFrom.outEdges, sFrom.outEdgeKeys, sFrom.outEdgeIdx, from, k)
	sTo := g.shardFor(to)
	removeEdgeFromBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, to, k)
	sFrom.repoEdgeRemove(srcRepo, removed)
	g.edgeMutGen.Add(1)
	return true
}

// EdgeAdjacencyForKinds 内存实现：按边类型+节点类型联合迭代边邻接关系
// 单次遍历全量边，同时过滤边类型、起点与终点节点类型，返回(源节点ID,目标节点ID)对
// 空边类型或空节点类型列表直接返回空迭代器，与磁盘后端行为保持一致
func (g *Graph) EdgeAdjacencyForKinds(edgeKinds []basetypes.EdgeKind, nodeKinds []basetypes.NodeKind) iter.Seq[[2]string] {
	if len(edgeKinds) == 0 || len(nodeKinds) == 0 {
		return func(yield func([2]string) bool) {}
	}
	eset := make(map[basetypes.EdgeKind]struct{}, len(edgeKinds))
	for _, k := range edgeKinds {
		if k == "" {
			continue
		}
		eset[k] = struct{}{}
	}
	nset := make(map[basetypes.NodeKind]struct{}, len(nodeKinds))
	for _, k := range nodeKinds {
		if k == "" {
			continue
		}
		nset[k] = struct{}{}
	}
	if len(eset) == 0 || len(nset) == 0 {
		return func(yield func([2]string) bool) {}
	}
	return func(yield func([2]string) bool) {
		for _, e := range g.AllEdges() {
			if e == nil {
				continue
			}
			if _, ok := eset[e.Kind]; !ok {
				continue
			}
			from := g.GetNode(e.From)
			to := g.GetNode(e.To)
			if from == nil || to == nil {
				continue
			}
			if _, ok := nset[from.Kind]; !ok {
				continue
			}
			if _, ok := nset[to.Kind]; !ok {
				continue
			}
			if !yield([2]string{e.From, e.To}) {
				return
			}
		}
	}
}
