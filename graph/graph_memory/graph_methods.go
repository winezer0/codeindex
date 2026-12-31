package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// New creates a brand-new empty in-memory graph instance.
func New() *Graph {
	g := &Graph{importBindings: make(map[string][]graph_store.ImportBinding), scopes: make(map[string]scope.CodeScope), scopesByTuple: make(map[scopeTuple]string), resolutionGate: make(chan struct{}, 1)}
	g.snapshotNamespace = graph_store.NewSnapshotNamespace()
	g.resolutionGate <- struct{}{}
	// Initialize all data shards
	for i := range g.shards {
		g.shards[i] = newShard()
	}
	return g
}

// BackendName identifies the in-memory graph backend.
func (g *Graph) BackendName() string { return "memory" }
func (g *Graph) AcquireResolution(ctx context.Context) (func(), error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-g.resolutionGate:
		return func() { g.resolutionGate <- struct{}{} }, nil
	}
}

// AddNode inserts or updates a single node in the graph and maintains all secondary indexes.
// Idempotency: re-adding a node with the same ID overwrites the existing data in place,
// producing no duplicates. When the node's file path / name / repo identifier changes,
// index data is migrated atomically under the shard lock.
func (g *Graph) addNode(n *basetypes.Node) error {
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	s := g.shardFor(n.ID)
	if err := graph_store.CheckNativeNodeReplacement(s.nodes[n.ID], n); err != nil {
		return err
	}
	if err := g.nodeOrdinals.Add([]string{n.ID}); err != nil {
		return err
	}
	s.mu.Lock()
	g.addNodeLocked(s, n)
	g.edgeMutGen.Add(1)
	s.mu.Unlock()
	return nil
}

// addNodeLocked is the core implementation of AddNode.
// Precondition: the caller must already hold the write lock on the current shard.
// Primarily reused by the AddBatch interface, which batches operations to coalesce lock
// contention and improve throughput.
func (g *Graph) addNodeLocked(s *shard, n *basetypes.Node) {
	basetypes.NormalizeNodeLocation(n)
	prev, hadPrev := s.nodes[n.ID]
	// Subtract the previous size/count before overwriting; the new
	// node's contribution is re-added after the PkgName-preservation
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
			// paths route through applyPkgName which always stamps
			// the active idx.repoPrefix on the new node) and previously
			// caused per-repo `byRepo[prefix]` to drain mid-warmup,
			// breaking RepoStats / RepoMemoryEstimate / repository-filtered queries.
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

// AddBatch inserts nodes and edges in bulk, grouped by shard, acquiring each shard's
// write lock only once. Optimization: replaces per-item AddNode/AddEdge lock churn with
// per-shard locking, greatly reducing lock contention. Background: during cold-start
// resolution, large numbers of goroutines were blocked on lock contention; the batched
// approach improves overall throughput. Note: cross-shard edges have a brief temporal
// ordering gap — the source-shard out-edge is written first, the target-shard in-edge
// slightly later. The warmup phase holds a global resolution lock, so business logic does
// not depend on cross-shard edge strong atomic consistency.
func (g *Graph) addBatch(nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if len(nodes) > 0 {
		g.snapshotMu.Lock()
		defer g.snapshotMu.Unlock()
	} else {
		g.snapshotMu.RLock()
		defer g.snapshotMu.RUnlock()
	}
	if len(nodes) == 0 && len(edges) == 0 {
		return nil
	}
	ids := make([]string, 0, len(nodes))
	var nodesByShard [numShards][]*basetypes.Node
	var outEdgesByShard [numShards][]*basetypes.Edge
	var inEdgesByShard [numShards][]*basetypes.Edge
	var nativeNodes map[string]*basetypes.Node
	for _, n := range nodes {
		if n == nil || n.ID == "" {
			continue
		}
		i := shardIdx(n.ID)
		if graph_store.IsScopedNativeNode(n) {
			if err := graph_store.CheckNativeNodeReplacement(g.shards[i].nodes[n.ID], n); err != nil {
				return err
			}
			if err := graph_store.CheckNativeNodeReplacement(nativeNodes[n.ID], n); err != nil {
				return err
			}
			if nativeNodes == nil {
				nativeNodes = make(map[string]*basetypes.Node)
			}
			nativeNodes[n.ID] = n
		}
		ids = append(ids, n.ID)
		nodesByShard[i] = append(nodesByShard[i], n)
	}
	if len(ids) > 0 {
		if err := g.nodeOrdinals.Add(ids); err != nil {
			return err
		}
	}
	for _, e := range edges {
		if e == nil {
			continue
		}
		e.NormalizeEdge()
		basetypes.NormalizeEdgeLocation(e)
		outEdgesByShard[shardIdx(e.From)] = append(outEdgesByShard[shardIdx(e.From)], e)
		inEdgesByShard[shardIdx(e.To)] = append(inEdgesByShard[shardIdx(e.To)], e)
	}
	for i := range numShards {
		if len(nodesByShard[i]) == 0 && len(outEdgesByShard[i]) == 0 && len(inEdgesByShard[i]) == 0 {
			continue
		}
		s := g.shards[i]
		s.mu.Lock()
		edgeMutations := uint64(len(nodesByShard[i]))
		var identityRevisions int64
		for _, n := range nodesByShard[i] {
			g.addNodeLocked(s, n)
		}
		// Out-side writes own the "was this a new insert?" signal that
		// drives the per-repo edge counter and the "did Origin change?"
		// signal that drives the identity-revision counter — the in-side
		// write is bookkeeping only and charges neither (mirrors
		// AddEdge's behaviour).
		for _, e := range outEdgesByShard[i] {
			existing := mutationEdgeFromShardLocked(s, basetypes.EdgeKeyOf(e))
			inserted, originChanged := addEdgeToBucket(s.outEdges, s.outEdgeKeys, s.outEdgeIdx, e.From, e)
			if originChanged {
				identityRevisions++
			}
			if inserted || existing != nil {
				edgeMutations++
			}
			var srcRepo string
			if src, ok := s.nodes[e.From]; ok && src != nil {
				srcRepo = src.RepoPrefix
			}
			if inserted {
				s.repoEdgeAdd(srcRepo, e)
			} else if existing != nil {
				s.repoEdgeReplace(srcRepo, existing, e)
			}
		}
		for _, e := range inEdgesByShard[i] {
			addEdgeToBucket(s.inEdges, s.inEdgeKeys, s.inEdgeIdx, e.To, e)
		}
		if identityRevisions > 0 {
			g.edgeIdentityRevisions.Add(identityRevisions)
		}
		if edgeMutations > 0 {
			g.edgeMutGen.Add(edgeMutations)
		}
		s.mu.Unlock()
	}
	return nil
}

// AddEdge inserts or updates a directed edge in the graph.
// Locks both the "source node shard" and the "target node shard" to guarantee out-edge /
// in-edge data consistency. Idempotency: edges with identical (source, target, kind,
// file, line) overwrite the slot in place, updating metadata without creating duplicates.
// Fixes the bug of duplicate edge construction after restart.
func (g *Graph) addEdge(e *basetypes.Edge) {
	if e == nil {
		return
	}
	e.NormalizeEdge()
	basetypes.NormalizeEdgeLocation(e)
	unlock := g.lockTwoWrite(e.From, e.To)
	defer unlock()
	sFrom := g.shardFor(e.From)
	sTo := g.shardFor(e.To)
	existing := g.mutationEdgeLocked(basetypes.EdgeKeyOf(e))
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
	if inserted || existing != nil {
		g.edgeMutGen.Add(1)
	}
	var srcRepo string
	if src, ok := sFrom.nodes[e.From]; ok && src != nil {
		srcRepo = src.RepoPrefix
	}
	if inserted {
		sFrom.repoEdgeAdd(srcRepo, e)
	} else if existing != nil {
		sFrom.repoEdgeReplace(srcRepo, existing, e)
	}
}

func mutationEdgeFromShardLocked(shard *shard, key basetypes.EdgeKey) *basetypes.Edge {
	if shard == nil {
		return nil
	}
	positions := shard.outEdgeIdx[key.From]
	position, exists := positions[basetypes.HashEdgeKey(key)]
	if !exists || position >= len(shard.outEdges[key.From]) {
		return nil
	}
	return shard.outEdges[key.From][position]
}

// shardFor returns the shard instance responsible for the given node / edge ID.
func (g *Graph) shardFor(id string) *shard {
	return g.shards[shardIdx(id)]
}

// GetNode retrieves a node by ID; returns nil if it does not exist.
func (g *Graph) getNode(id string) *basetypes.Node {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	s := g.shardFor(id)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nodes[id]
}

// NodeCount returns the total number of nodes in the entire graph.
func (g *Graph) nodeCount() int {
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		total += len(s.nodes)
		s.mu.RUnlock()
	}
	return total
}

// EdgeCount returns the total number of out-edges in the entire graph.
func (g *Graph) edgeCount() int {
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

// AllNodes returns a snapshot of all nodes.
// Acquires read locks on all shards to guarantee a consistent overall data view.
// Suitable for scenarios requiring a complete, stable node set: data snapshots,
// contract extraction, etc.
func (g *Graph) allNodes() []*basetypes.Node {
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

// AllEdges returns a snapshot of all out-edges in the graph, with a built-in cache.
// The cache is governed by the version counter edgeMutGen: when no inserts, deletes, or
// mutations have occurred, the cached slice is reused directly. Any edge change increments
// the version, and the next call rebuilds the snapshot and updates the cache.
//
// Performance context: with tens of millions of edges, a single snapshot occupies roughly
// 32 MB; during cold-start analysis the original logic repeatedly re-allocated, causing
// massive heap overhead. After caching, only one allocation is made per version.
//
// Caller constraint: the returned slice must be treated as read-only — mutating slice
// elements causes data races. The underlying Edge instances are shared with the graph and
// may be modified by ReindexEdge and SetEdgeProvenance; readers observe those changes live.
func (g *Graph) allEdges() []*basetypes.Edge {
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

// Stats aggregates graph-wide metrics by node type and programming language,
// returning the overall statistics.
func (g *Graph) stats() graph_store.GraphStats {
	g.lockAllRead()
	defer g.unlockAllRead()
	byKind := make(map[string]int)
	byLang := make(map[string]int)
	totalNodes := 0
	for _, s := range g.shards {
		for _, n := range s.nodes {
			totalNodes++
			byKind[string(n.Kind)]++
			byLang[n.Language]++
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
