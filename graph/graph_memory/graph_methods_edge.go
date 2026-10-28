package graph_memory

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// EdgesByKind iterates over all edges matching the given kind.
// In-memory implementation: fetches all edges first, then filters while iterating;
// cost is equivalent to the traditional full-scan approach.
// The on-disk backend uses a dedicated index for scanning and performs better.
func (g *Graph) edgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, e := range g.allEdges() {
			if e == nil || e.Kind != kind {
				continue
			}
			if !yield(e) {
				return
			}
		}
	}
}

// EdgesByKinds iterates over all edges matching any of the given kinds (in-memory reference).
// Scans all edges once and matches against a kind set; compatible with the legacy
// scan-and-filter approach. The on-disk backend converts this into an IN condition query
// to avoid multiple individual queries or a full scan.
// An empty kinds list yields nothing, matching on-disk backend behavior.
// SetEdgeProvenanceBatch sets edge provenance in bulk; the batch version of the
// single-edge setter. The in-memory side applies updates one at a time; the on-disk
// backend merges them into a single transaction for efficiency.
// Returns the total number of edges whose provenance actually changed, consistent with
// the sum of calling the single-edge interface repeatedly.
func (g *Graph) setEdgeProvenanceBatch(batch []graph_store.EdgeProvenanceUpdate) int {
	changed := 0
	for _, u := range batch {
		if u.Edge == nil {
			continue
		}
		if g.setEdgeProvenance(u.Edge, u.NewOrigin) {
			changed++
		}
	}
	return changed
}

// InEdgeCountsByKind (in-memory): counts incoming edges per node grouped by edge kind.
// Iterates edges of the specified kinds and aggregates in-edge counts per target node.
// Kinds are deduplicated upfront to avoid double-counting.
// The in-memory side uses scan-and-aggregate logic; the on-disk backend can aggregate
// directly via its index without loading all edge data.
// EdgeKindCounts (in-memory): counts all edges grouped by edge kind.
// Scans all edges once and aggregates by kind; the on-disk backend can optimize with a
// GROUP BY aggregate query. Returns nil when the graph has no edges, so callers can use a
// single nil check.
// SetEdgeProvenance modifies the provenance (Origin) of an existing edge in the graph.
// This is the only legitimate entry point for mutation. Logically equivalent to deleting
// the old edge identity and inserting a new one: Origin participates in the identity
// hash, so even when the edge's logical primary key (source, target, kind, file, line)
// and its storage slot are unchanged, the old identity is retired and a new one is minted.
//
// The method computes the edge's identity hash before and after the change:
//   - If the hashes are equal, the new provenance matches the old; no mutation is
//     performed and it returns false.
//   - If the hashes differ, the edge's Origin field is updated. Confidence is
//     always derived from OriginScore and is never copied or stored. The global
//     edge identity revision counter is incremented, and it returns true.
//
// Directly mutating an in-graph edge's Origin field is forbidden: that bypasses the
// revision counter and corrupts provenance data. All Origin changes must go through this
// method so that mutations are uniformly observable via EdgeIdentityRevisions.
func (g *Graph) setEdgeProvenance(e *basetypes.Edge, newOrigin string) bool {
	if e == nil {
		return false
	}
	unlock := g.lockTwoWrite(e.From, e.To)
	defer unlock()
	stored := g.mutationEdgeLocked(basetypes.EdgeKeyOf(e))
	if stored == nil || stored.Origin == newOrigin {
		return false
	}
	old := graph_store.CloneEdge(stored)
	stored.Origin = newOrigin
	e.Origin = newOrigin
	g.shardFor(e.From).repoEdgeReplace(g.nodeRepoLocked(e.From), old, stored)
	g.edgeIdentityRevisions.Add(1)
	g.edgeMutGen.Add(1)
	return true
}

// persistEdgeAttributes merges mutable evidence into the stored edge identity.
func (g *Graph) persistEdgeAttributes(e *basetypes.Edge) {
	if e == nil {
		return
	}
	e.NormalizeEdge()
	unlock := g.lockTwoWrite(e.From, e.To)
	defer unlock()
	sFrom := g.shardFor(e.From)
	hash := basetypes.HashEdgeKey(basetypes.EdgeKeyOf(e))
	position, ok := sFrom.outEdgeIdx[e.From][hash]
	if !ok || position < 0 || position >= len(sFrom.outEdges[e.From]) {
		return
	}
	stored := sFrom.outEdges[e.From][position]
	if stored == nil || basetypes.EdgeKeyOf(stored) != basetypes.EdgeKeyOf(e) {
		return
	}
	old := graph_store.CloneEdge(stored)
	next := graph_store.CloneEdge(e)
	next.Vias = basetypes.MergeVias(stored.Vias, next.Vias)
	*stored = *next
	sFrom.repoEdgeReplace(g.nodeRepoLocked(e.From), old, stored)
	if old.Origin != stored.Origin {
		g.edgeIdentityRevisions.Add(1)
	}
	g.edgeMutGen.Add(1)
}

// RemoveEdge deletes the specified edge by source, target, and kind.
// Returns true if the edge was found and removed. When multiple edges share the same
// (from, to, kind) but differ in file/line, only the first one encountered is removed.
func (g *Graph) removeEdge(from, to string, kind basetypes.EdgeKind) bool {
	unlock := g.lockTwoWrite(from, to)
	defer unlock()
	sFrom := g.shardFor(from)
	outList := sFrom.outEdges[from]
	outKeys := sFrom.outEdgeKeys[from]
	type storedEdge struct {
		edge *basetypes.Edge
		key  basetypes.EdgeHash
	}
	matches := make([]storedEdge, 0)
	for i, e := range outList {
		if e.To == to && e.Kind == kind {
			matches = append(matches, storedEdge{edge: e, key: outKeys[i]})
		}
	}
	if len(matches) == 0 {
		return false
	}
	var srcRepo string
	if src, ok := sFrom.nodes[from]; ok && src != nil {
		srcRepo = src.RepoPrefix
	}
	sTo := g.shardFor(to)
	for _, match := range matches {
		// Use insertion-time keys so removal remains robust against pointer mutation.
		removeEdgeFromBucket(sFrom.outEdges, sFrom.outEdgeKeys, sFrom.outEdgeIdx, from, match.key)
		removeEdgeFromBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, to, match.key)
		sFrom.repoEdgeRemove(srcRepo, match.edge)
	}
	g.edgeMutGen.Add(1)
	return true
}

// removeEdgeByKey removes one exact edge identity from the in-memory graph.
func (g *Graph) removeEdgeByKey(key basetypes.EdgeKey) bool {
	unlock := g.lockTwoWrite(key.From, key.To)
	defer unlock()
	sFrom := g.shardFor(key.From)
	hash := basetypes.HashEdgeKey(key)
	positions := sFrom.outEdgeIdx[key.From]
	position, ok := positions[hash]
	if !ok {
		return false
	}
	outList := sFrom.outEdges[key.From]
	if position < 0 || position >= len(outList) {
		return false
	}
	removed := outList[position]
	if removed == nil || removed.From != key.From || removed.To != key.To || removed.Kind != key.Kind || basetypes.EdgeKeyOf(removed) != key {
		return false
	}
	srcRepo := ""
	if source, exists := sFrom.nodes[key.From]; exists && source != nil {
		srcRepo = source.RepoPrefix
	}
	removeEdgeFromBucket(sFrom.outEdges, sFrom.outEdgeKeys, sFrom.outEdgeIdx, key.From, hash)
	sTo := g.shardFor(key.To)
	removeEdgeFromBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, key.To, hash)
	sFrom.repoEdgeRemove(srcRepo, removed)
	g.edgeMutGen.Add(1)
	return true
}

// EdgeAdjacencyForKinds (in-memory): iterates edge adjacency filtered by edge kind + node kind.
// Scans all edges once, filtering by edge kind as well as source/target node kind, and
// yields (source node ID, target node ID) pairs. Empty edge kinds or empty node kinds
// yield an empty iterator, matching on-disk backend behavior.
