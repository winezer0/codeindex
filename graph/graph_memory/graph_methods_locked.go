package graph_memory

import "github.com/winezer0/parser/basetypes"

// lockEdgeMutationWrite locks only shards touched by one edge mutation.
func (g *Graph) lockEdgeMutationWrite(mutation basetypes.EdgeMutation) func() {
	g.snapshotMu.RLock()
	var affected [numShards]bool
	for _, key := range mutation.RemoveKeys {
		affected[shardIdx(key.From)] = true
		affected[shardIdx(key.To)] = true
	}
	for _, replacement := range mutation.Replacements {
		for _, key := range []basetypes.EdgeKey{replacement.OldKey, basetypes.EdgeKeyOf(replacement.New)} {
			affected[shardIdx(key.From)] = true
			affected[shardIdx(key.To)] = true
		}
	}
	for _, edge := range mutation.UpsertEdges {
		if edge != nil {
			affected[shardIdx(edge.From)] = true
			affected[shardIdx(edge.To)] = true
		}
	}
	for index, required := range affected {
		if required {
			g.shards[index].mu.Lock()
		}
	}
	return func() {
		for index := len(affected) - 1; index >= 0; index-- {
			if affected[index] {
				g.shards[index].mu.Unlock()
			}
		}
		g.snapshotMu.RUnlock()
	}
}

// lockTwoWrite locks two shards in ascending shard-index order to avoid deadlocks.
// When both IDs map to the same shard only one lock is acquired; returns an unlock
// closure the caller can defer.
func (g *Graph) lockTwoWrite(idA, idB string) func() {
	g.snapshotMu.RLock()
	a := shardIdx(idA)
	b := shardIdx(idB)
	if a == b {
		s := g.shards[a]
		s.mu.Lock()
		return func() {
			s.mu.Unlock()
			g.snapshotMu.RUnlock()
		}
	}
	lo, hi := a, b
	if lo > hi {
		lo, hi = hi, lo
	}
	sLo := g.shards[lo]
	sHi := g.shards[hi]
	sLo.mu.Lock()
	sHi.mu.Lock()
	return func() {
		sHi.mu.Unlock()
		sLo.mu.Unlock()
		g.snapshotMu.RUnlock()
	}
}

// lockThreeWrite locks up to three shards: acquires in ascending index order and merges
// duplicates. Used by the edge-redirect logic ReindexEdge, which mutates the source
// shard's out-edge index and both in-edge containers. Omitting any shard would race with
// a concurrent AddEdge and trigger a concurrent map-read/write panic inside addEdgeToBucket.
func (g *Graph) lockThreeWrite(idA, idB, idC string) func() {
	g.snapshotMu.RLock()
	a, b, c := shardIdx(idA), shardIdx(idB), shardIdx(idC)
	// Sort (a, b, c) ascending without allocating a slice.
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	// Dedupe: lock each distinct index once.
	idxs := [3]int{a, -1, -1}
	n := 1
	if b != a {
		idxs[n] = b
		n++
	}
	if c != b && c != a {
		idxs[n] = c
		n++
	}
	for i := 0; i < n; i++ {
		g.shards[idxs[i]].mu.Lock()
	}
	return func() {
		for i := n - 1; i >= 0; i-- {
			g.shards[idxs[i]].mu.Unlock()
		}
		g.snapshotMu.RUnlock()
	}
}

// lockAllWrite / lockAllRead lock all shards in order.
// Used for operations that need to touch the whole graph: full node traversal, global
// statistics, repo eviction, etc. The caller must pair the call with unlockAllWrite /
// unlockAllRead to release the locks.
func (g *Graph) lockAllWrite() {
	g.snapshotMu.Lock()
	for _, s := range g.shards {
		s.mu.Lock()
	}
}

// unlockAllWrite releases all shard write locks in reverse order.
// Paired with lockAllWrite, following the "lock forward, unlock backward" convention.
func (g *Graph) unlockAllWrite() {
	for i := len(g.shards) - 1; i >= 0; i-- {
		g.shards[i].mu.Unlock()
	}
	g.snapshotMu.Unlock()
}

// lockAllRead acquires read-shared locks on all shards in order.
// Used for whole-graph read-only operations; read locks are mutually concurrent but
// block all writes.
func (g *Graph) lockAllRead() {
	g.snapshotMu.RLock()
	for _, s := range g.shards {
		s.mu.RLock()
	}
}

// unlockAllRead releases all shard read-shared locks in reverse order.
// Must be paired with lockAllRead to prevent lock leaks.
func (g *Graph) unlockAllRead() {
	for i := len(g.shards) - 1; i >= 0; i-- {
		g.shards[i].mu.RUnlock()
	}
	g.snapshotMu.RUnlock()
}
