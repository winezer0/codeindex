package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// ReindexEdges 批量执行边重索引操作，为单条 ReindexEdge 的批量版本
// 内存存储无单次事务开销，直接循环逐条执行；该批量接口主要为磁盘后端设计，
// 可将多次事务合并为一次提交，大幅降低磁盘IO开销
func (g *Graph) ReindexEdges(batch []graph_store.EdgeReindex) {
	for _, r := range batch {
		// 过滤空边对象，避免空指针异常
		if r.Edge == nil {
			continue
		}
		g.ReindexEdge(r.Edge, r.OldTo)
	}
}

// ReindexEdge 边重索引：当边的目标节点 To 被修改后，更新入边索引
// 典型场景：解析器将未解析标识 unresolved::X 修正为真实目标节点
// oldTo 为边修改前的原始目标节点ID
//
// 该操作会同步更新三处附属索引：
// 1. 源节点对应的出边索引（边主键依赖目标节点，因此需要更新）
// 2. 从旧目标节点的入边索引中移除当前边记录
// 3. 在新目标节点的入边索引中添加当前边记录
func (g *Graph) ReindexEdge(e *basetypes.Edge, oldTo string) {
	if oldTo == e.To {
		return
	}
	// Must lock the From shard too — we mutate sFrom.outEdgeIdx below,
	// and without its lock a concurrent AddEdge on From panics the
	// runtime with "concurrent map read and map write".
	unlock := g.lockThreeWrite(e.From, oldTo, e.To)
	defer unlock()

	// Old identity uses oldTo; the current edge struct already has the
	// new To set, so we reconstruct the key before mutation.
	oldKey := basetypes.HashEdgeKey(basetypes.EdgeKey{From: e.From, To: oldTo, Kind: e.Kind, FilePath: e.FilePath, Line: e.Line})
	newKey := basetypes.HashEdgeKey(basetypes.KeyOf(e))

	sFrom := g.shardFor(e.From)
	// outEdges slot position doesn't move — only the key under which
	// the sidecar records it changes. Avoid a churn of slice growth by
	// swapping the sidecar entry in place.
	//
	// The parallel outEdgeKeys slice MUST be updated alongside
	// outEdgeIdx. removeEdgeFromBucket reads outEdgeKeys[pos] to
	// learn the swapped slot's insertion-time key during swap-with-
	// last; leaving outEdgeKeys stale here would re-insert the old
	// key into outEdgeIdx pointing at a swapped position, and the
	// next swap on that key would compute a pos past the (now
	// shorter) slice — the exact index-out-of-range panic that
	// surfaces during evictEdgesLocked when warmup retargets a lot
	// of edges via ReindexEdge.
	if fromIdx, ok := sFrom.outEdgeIdx[e.From]; ok {
		if pos, exists := fromIdx[oldKey]; exists {
			delete(fromIdx, oldKey)
			fromIdx[newKey] = pos
			if keys, ok := sFrom.outEdgeKeys[e.From]; ok && pos < len(keys) {
				keys[pos] = newKey
			}
		}
	}

	// Move from the old target's inEdges bucket to the new one.
	sOld := g.shardFor(oldTo)
	removeEdgeFromBucket(sOld.inEdges, sOld.inEdgeKeys, sOld.inEdgeIdx, oldTo, oldKey)
	sNew := g.shardFor(e.To)
	addEdgeToBucket(sNew.inEdges, sNew.inEdgeKeys, sNew.inEdgeIdx, e.To, e)
	// No edgeMutGen bump here: outEdges retains the same *Edge slot,
	// and the cached AllEdges slice holds pointers — readers see the
	// already-mutated e.To via that pointer. The cache stays valid.
}
