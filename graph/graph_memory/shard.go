package graph_memory

import (
	"sync"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/parser/basetypes"
)

// numShards controls the number of write shards for the code graph, used to
// distribute write pressure.
// Sharding rule: node IDs are assigned to different shards via FNV hashing,
// and each shard has its own independent read-write lock.
// Advantage: when multiple index threads write to different nodes in parallel,
// they do not contend on the same lock, greatly improving concurrency performance.
// The default value of 16 is optimal: it balances load on mainstream 8-core/12-core
// machines while keeping the total shard count low enough that full-scan operations
// (query all nodes, statistics, repo eviction) have lower overhead.
//
// Trade-off: the original graph had a single global lock; it is now split into 16
// independent locks. Cross-shard operations (e.g., adding an edge where source and
// target nodes belong to different shards, or full reads) lock multiple shards
// simultaneously. To prevent deadlocks, the code must always acquire locks in
// ascending order of shard index.
const numShards = 16

// shardIdx computes the shard index for a given ID using the FNV-1a hash algorithm.
// The hash logic is implemented manually to avoid heap allocation from the
// standard library fnv.New32a(). This method is on the hottest execution path
// of the graph (called for every node/edge insert/delete/query), so it
// significantly reduces memory allocation overhead during cold-start indexing.
func shardIdx(id string) int {
	var h uint32 = 2166136261
	for i := 0; i < len(id); i++ {
		h ^= uint32(id[i])
		h *= 16777619
	}
	return int(h % numShards)
}

// shard represents a single data shard of the graph. Each shard is responsible for:
// - storing the subset of node metadata whose IDs hash to this shard
// - out-edges whose source node resides in this shard
// - in-edges whose target node resides in this shard
// Secondary indexes within a shard (byName / byFile, etc.) only contain nodes
// belonging to that shard; aggregate queries must traverse all shards and merge results.
//
// All slice-based secondary indexes are paired with an "Idx" auxiliary index that
// records the position of each entry ID within the slice, enforcing two core invariants:
//
//  1. Idempotent writes: AddNode / AddEdge first consults the auxiliary index; on
//     duplicate insertion, the existing slot is overwritten in place, preventing
//     data doubling when re-running the index pipeline after loading a snapshot (fixes B1).
//
//  2. O(1) removal (swap-with-last): when deleting a node from a large slice, the
//     last element is swapped into the target position before shrinking, replacing
//     the original O(N) scan-and-delete. Iteration order changes, but scenarios
//     requiring stable ordering (e.g., snapshot encoding) sort upfront.
type shard struct {
	mu       sync.RWMutex
	nodes    map[string]*basetypes.Node   // node ID -> node metadata
	outEdges map[string][]*basetypes.Edge // source node ID -> out-edge list
	inEdges  map[string][]*basetypes.Edge // target node ID -> in-edge list
	byFile   map[string][]*basetypes.Node // file path -> node list
	byName   map[string][]*basetypes.Node // node name -> node list
	byQual   map[string]*basetypes.Node   // qualified name -> node
	byRepo   map[string][]*basetypes.Node // repo prefix -> nodes belonging to this shard
	// Auxiliary position indexes: read logic is unchanged (still iterates slices);
	// only write logic depends on these maps.
	byFileIdx  map[string]map[string]int             // filePath -> id -> position
	byNameIdx  map[string]map[string]int             // name -> id -> position
	byRepoIdx  map[string]map[string]int             // repoPrefix -> id -> position
	outEdgeIdx map[string]map[basetypes.EdgeHash]int // fromID -> edge hash -> position
	inEdgeIdx  map[string]map[basetypes.EdgeHash]int // toID -> edge hash -> position
	// Original edge-hash backup: stored in parallel with outEdges / inEdges,
	// capturing the hash at insertion time. Solves the index-invalidating /
	// out-of-bounds panic caused by swap-with-last after an edge redirect
	// (modifying Edge.To), where the live hash had already changed; removal /
	// swap logic uses the original hash directly.
	outEdgeKeys map[string][]basetypes.EdgeHash // fromID -> position -> original edge hash
	inEdgeKeys  map[string][]basetypes.EdgeHash // toID -> position -> original edge hash
	// Repo-level memory statistics: maintained under the shard write lock to
	// avoid full-scan overhead. RepoMemoryEstimate complexity drops from
	// O(total nodes + total edges) to O(number of shards).
	// Edge memory is attributed to the source node's repo, consistent with
	// the legacy AllEdges accounting.
	repoNodeBytes map[string]uint64 // repo prefix -> node byte count
	repoNodeCount map[string]int    // repo prefix -> node count
	repoEdgeBytes map[string]uint64 // repo prefix -> edge byte count
	repoEdgeCount map[string]int    // repo prefix -> edge count
}

func newShard() *shard {
	return &shard{
		nodes:         make(map[string]*basetypes.Node),
		outEdges:      make(map[string][]*basetypes.Edge),
		inEdges:       make(map[string][]*basetypes.Edge),
		byFile:        make(map[string][]*basetypes.Node),
		byName:        make(map[string][]*basetypes.Node),
		byQual:        make(map[string]*basetypes.Node),
		byRepo:        make(map[string][]*basetypes.Node),
		byFileIdx:     make(map[string]map[string]int),
		byNameIdx:     make(map[string]map[string]int),
		byRepoIdx:     make(map[string]map[string]int),
		outEdgeIdx:    make(map[string]map[basetypes.EdgeHash]int),
		inEdgeIdx:     make(map[string]map[basetypes.EdgeHash]int),
		outEdgeKeys:   make(map[string][]basetypes.EdgeHash),
		inEdgeKeys:    make(map[string][]basetypes.EdgeHash),
		repoNodeBytes: make(map[string]uint64),
		repoNodeCount: make(map[string]int),
		repoEdgeBytes: make(map[string]uint64),
		repoEdgeCount: make(map[string]int),
	}
}

// repoNodeAdd registers a node into the statistics for its repo prefix.
// The caller must hold the current shard's read-write lock.
// Nodes without a repo prefix (single-repo mode, virtual synthetic nodes)
// are skipped and return immediately.
func (s *shard) repoNodeAdd(n *basetypes.Node) {
	if n == nil || n.RepoPrefix == "" {
		return
	}
	// Accumulate node byte count and node total
	s.repoNodeBytes[n.RepoPrefix] += estimate.NodeBytes(n)
	s.repoNodeCount[n.RepoPrefix]++
}

// repoNodeRemove reverses the node's repo statistics; used in pairs with repoNodeAdd.
// Clamps to zero on underflow to prevent unsigned integer (uint64) wrap-around.
func (s *shard) repoNodeRemove(n *basetypes.Node) {
	if n == nil || n.RepoPrefix == "" {
		return
	}
	b := estimate.NodeBytes(n)
	if cur := s.repoNodeBytes[n.RepoPrefix]; cur >= b {
		s.repoNodeBytes[n.RepoPrefix] = cur - b
	} else {
		s.repoNodeBytes[n.RepoPrefix] = 0
	}
	if s.repoNodeCount[n.RepoPrefix] > 0 {
		s.repoNodeCount[n.RepoPrefix]--
	}
	if s.repoNodeBytes[n.RepoPrefix] == 0 && s.repoNodeCount[n.RepoPrefix] == 0 {
		delete(s.repoNodeBytes, n.RepoPrefix)
		delete(s.repoNodeCount, n.RepoPrefix)
	}
}

// repoEdgeAdd records edge memory and count statistics under the source node's repo prefix.
// The source repo prefix parsed at insertion time is stored directly; subsequent
// target mutations and re-indexing do not need to re-query the source node, improving efficiency.
func (s *shard) repoEdgeAdd(repoPrefix string, e *basetypes.Edge) {
	if repoPrefix == "" || e == nil {
		return
	}
	// Accumulate edge byte count and edge total for the current repo
	s.repoEdgeBytes[repoPrefix] += estimate.EdgeBytes(e)
	s.repoEdgeCount[repoPrefix]++
}

// repoEdgeRemove reverses the repoEdgeAdd operation; used in pairs.
// Followes the same zero-clamp protection as node removal to prevent unsigned integer underflow.
func (s *shard) repoEdgeRemove(repoPrefix string, e *basetypes.Edge) {
	if repoPrefix == "" || e == nil {
		return
	}
	b := estimate.EdgeBytes(e)
	// Deduct edge byte count; clamp to zero on underflow to prevent uint64 wrap-around
	if cur := s.repoEdgeBytes[repoPrefix]; cur >= b {
		s.repoEdgeBytes[repoPrefix] = cur - b
	} else {
		s.repoEdgeBytes[repoPrefix] = 0
	}
	// Decrement edge count, ensuring the value stays valid
	if s.repoEdgeCount[repoPrefix] > 0 {
		s.repoEdgeCount[repoPrefix]--
	}
	// Edge statistics for this repo are fully cleared; delete the key to release memory
	if s.repoEdgeBytes[repoPrefix] == 0 && s.repoEdgeCount[repoPrefix] == 0 {
		delete(s.repoEdgeBytes, repoPrefix)
		delete(s.repoEdgeCount, repoPrefix)
	}
}

// repoEdgeReplace refreshes memory bytes for an in-place logical edge overwrite.
func (s *shard) repoEdgeReplace(repoPrefix string, oldEdge, newEdge *basetypes.Edge) {
	if repoPrefix == "" || oldEdge == nil || newEdge == nil {
		return
	}
	oldBytes := estimate.EdgeBytes(oldEdge)
	if current := s.repoEdgeBytes[repoPrefix]; current >= oldBytes {
		s.repoEdgeBytes[repoPrefix] = current - oldBytes
	} else {
		s.repoEdgeBytes[repoPrefix] = 0
	}
	s.repoEdgeBytes[repoPrefix] += estimate.EdgeBytes(newEdge)
}
