package graph_memory

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// EdgesWithUnresolvedTarget iterates over all edges whose target is unresolved.
// Filters edges whose target address carries the UNRS:: prefix; this is the core method
// the resolver uses to select pending edges. Supports both the bare form UNRS::<name>
// and the multi-repo composite form <repo>::UNRS::<name>.
// In-memory implementation: scans all edges and matches by prefix; the on-disk backend
// uses a target index for range-scan performance.
func (g *Graph) EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, e := range g.AllEdges() {
			if e == nil {
				continue
			}
			if !repoutils.IsUnresolvedTarget(e.To) {
				continue
			}
			if !yield(e) {
				return
			}
		}
	}
}

// DrainEdges iterates and yields all edges, releasing the graph's internal edge storage
// shard by shard. Semantics match DrainNodes; intended for persistence handoff only,
// not for general queries.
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

// GetOutEdges returns the out-edges of a node.
func (g *Graph) GetOutEdges(nodeID string) []*basetypes.Edge {
	s := g.shardFor(nodeID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.outEdges[nodeID]
	out := make([]*basetypes.Edge, len(src))
	copy(out, src)
	return out
}

// GetInEdges returns the in-edges of a node.
func (g *Graph) GetInEdges(nodeID string) []*basetypes.Edge {
	s := g.shardFor(nodeID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.inEdges[nodeID]
	out := make([]*basetypes.Edge, len(src))
	copy(out, src)
	return out
}

// GetOutEdgesByNodeIDs batch-queries out-edges for multiple nodes, returning a
// node-ID -> out-edge-list map. The in-memory implementation wraps the single-node
// query in a loop, with cost equivalent to a hand-written caller loop.
// This batch interface is primarily designed for the on-disk storage backend, which can
// coalesce N single-point lookups into one batch query for major I/O improvement.
// Returns nil for an empty input slice; automatically deduplicates node IDs; nodes that
// do not exist are omitted from the result.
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

// GetInEdgesByNodeIDs batch-queries in-edges for multiple nodes; the counterpart of
// GetOutEdgesByNodeIDs. Usage conventions match GetOutEdgesByNodeIDs.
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

// evictEdgesLocked is the shared edge-removal core used by both EvictFile and EvictRepo.
// The caller must hold the write lock on all shards.
//
// For every evicted node, its out-edge and in-edge records are removed. To clean the
// reverse index on the non-evicted endpoint, the swap-with-last algorithm is used.
// Each edge removal is O(1), far better than the old O(slice-size) full-filter scan.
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

// StructuralParentEdges queries structural inheritance / composition edges (in-memory reference).
// Scans all edges and keeps only extends, implements, and composes relation edges where
// both endpoints are type or interface nodes. Returns nil when the graph has no data or
// no matching edges.
func (g *Graph) StructuralParentEdges() []graph_store.StructuralParentEdgeRow {
	var out []graph_store.StructuralParentEdgeRow
	// Iterate the full edge set
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		// Only allow: extends, implements, composes structural relation edges
		switch e.Kind {
		case basetypes.EdgeExtends, basetypes.EdgeImplements, basetypes.EdgeComposes:
		default:
			continue
		}
		// Read the edge's source and target nodes
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		// Both endpoints must be type or interface nodes
		if from.Kind != basetypes.KindType && from.Kind != basetypes.KindInterface {
			continue
		}
		if to.Kind != basetypes.KindType && to.Kind != basetypes.KindInterface {
			continue
		}
		// Assemble the result row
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

// VerifyEdgeIdentities validates identity consistency for all edges.
// Iterates all edges and verifies that the source's out-edge and the target's in-edge
// point to the same *Edge instance with identical identity hashes.
// Under normal conditions, addEdgeToBucket stores the same pointer in both containers,
// so the data is necessarily consistent. Inconsistency indicates that code cloned the
// edge object and mutated Origin directly, updating only one adjacency view and leaving
// the two provenance records in conflict.
// Returns nil when all checks pass; on the first anomalous edge, returns an error
// containing details. This method is used in tests to ensure all provenance mutations go
// strictly through the SetEdgeProvenance entry point — no back-channel tampering.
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
