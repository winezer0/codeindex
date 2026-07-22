package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ReindexEdges performs batch edge reindexing; a batch version of the single ReindexEdge.
// The in-memory store has no per-transaction overhead, so it loops and executes one by one.
// This batch interface is primarily designed for disk-backed implementations, where multiple
// transactions can be merged into a single commit to significantly reduce disk I/O.
func (g *Graph) ReindexEdges(batch []graph_store.EdgeReindex) {
	for _, r := range batch {
		// Filter out nil edge objects to avoid nil pointer panics.
		if r.Edge == nil {
			continue
		}
		g.ReindexEdge(r.Edge, r.OldTo)
	}
}

// ReindexEdge edge reindexing: updates the incoming edge index when the edge's target node To is modified.
// Typical scenario: the resolver corrects an unresolved identifier UNRS::X to the real target node.
// oldTo is the original target node ID before the edge was modified.
//
// This operation synchronously updates three auxiliary indexes:
// 1. The outgoing edge index of the source node (the edge key depends on the target node, so it must be updated).
// 2. Remove the current edge record from the incoming edge index of the old target node.
// 3. Add the current edge record to the incoming edge index of the new target node.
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
	oldKey := basetypes.HashEdgeKey(basetypes.EdgeKey{From: e.From, To: oldTo, Kind: e.Kind, FilePath: e.SourceFile, Line: e.Line})
	newKey := basetypes.HashEdgeKey(basetypes.EdgeKeyOf(e))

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
