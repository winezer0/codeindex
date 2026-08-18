package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ReindexEdges performs batch edge reindexing; a batch version of the single ReindexEdge.
// The in-memory store has no per-transaction overhead, so it loops and executes one by one.
// This batch interface is primarily designed for disk-backed implementations, where multiple
// transactions can be merged into a single commit to significantly reduce disk I/O.
func (g *Graph) reindexEdges(batch []graph_store.EdgeReindex) {
	for _, r := range batch {
		// Filter out nil edge objects to avoid nil pointer panics.
		if r.Edge == nil {
			continue
		}
		if r.OldKey != nil {
			g.reindexEdgeByKey(r.Edge, *r.OldKey)
			continue
		}
		g.reindexEdge(r.Edge, r.OldTo)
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
func (g *Graph) reindexEdge(e *basetypes.Edge, oldTo string) {
	if e == nil || oldTo == e.To {
		return
	}
	oldKey := basetypes.EdgeKey{From: e.From, To: oldTo, Kind: e.Kind, FilePath: e.SourceFile, Line: e.Line}
	g.reindexEdgeByKey(e, oldKey)
}

// reindexEdgeByKey moves an edge whose full identity was captured before the
// caller changed it. Unlike reindexEdge, this remains correct when SourceFile
// or Line changed together with To.
func (g *Graph) reindexEdgeByKey(e *basetypes.Edge, oldKey basetypes.EdgeKey) {
	if e == nil {
		return
	}
	newKey := basetypes.EdgeKeyOf(e)
	if oldKey == newKey {
		return
	}
	// Must lock the From shard too — we mutate sFrom.outEdgeIdx below,
	// and without its lock a concurrent AddEdge on From panics the
	// runtime with "concurrent map read and map write".
	unlock := g.lockThreeWrite(oldKey.From, oldKey.To, e.To)
	defer unlock()
	oldHash := basetypes.HashEdgeKey(oldKey)
	newHash := basetypes.HashEdgeKey(newKey)

	sFrom := g.shardFor(oldKey.From)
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
	if fromIdx, ok := sFrom.outEdgeIdx[oldKey.From]; ok {
		if pos, exists := fromIdx[oldHash]; exists {
			delete(fromIdx, oldHash)
			fromIdx[newHash] = pos
			if keys, ok := sFrom.outEdgeKeys[oldKey.From]; ok && pos < len(keys) {
				keys[pos] = newHash
			}
		}
	}

	// Move from the old target's inEdges bucket to the new one.
	sOld := g.shardFor(oldKey.To)
	removeEdgeFromBucket(sOld.inEdges, sOld.inEdgeKeys, sOld.inEdgeIdx, oldKey.To, oldHash)
	sNew := g.shardFor(e.To)
	addEdgeToBucket(sNew.inEdges, sNew.inEdgeKeys, sNew.inEdgeIdx, e.To, e)
	// No edgeMutGen bump here: outEdges retains the same *Edge slot,
	// and the cached AllEdges slice holds pointers — readers see the
	// already-mutated e.To via that pointer. The cache stays valid.
}
