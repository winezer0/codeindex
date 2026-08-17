package graph_store

import (
	"iter"
	"sync"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/parser/basetypes"
)

// Store is the unified indexing persistence interface.
//
// Store intentionally retains synchronous lookup methods because parser,
// indexer, and resolver passes currently perform coordinated read/write
// mutations through one concrete store. It is not a GraphQuery read port:
// new query, MCP, or application code must depend on ContextReadPort or one
// of its narrower context interfaces. Removing the synchronous methods from
// Store is a separate migration after those mutation passes are split.
// It serves as the standard abstraction layer through which other project modules
// interact with graph data; the current sole implementation is the in-memory *Graph.
// Future plans add two more implementations: a local embedded disk database and a
// remote network client.
// This interface acts as a layered boundary, allowing upper-layer business code to
// remain completely unaware of the underlying storage type, enabling transparent
// storage switching.
//
// The method set is fully aligned with the current public API of *Graph, ensuring
// that existing code requires no modification and compiles and runs directly once
// the interface is implemented.
// Supplementary design notes:
//
//  1. Slice-based query methods (AllNodes / AllEdges / FindNodesByName, etc.)
//     load the full result set into memory. This form is friendly to in-memory
//     storage; for subsequent disk/remote storage implementations, iterator-based
//     versions will be added to avoid the memory pressure of loading massive data
//     at once.
//
//  2. Memory estimation methods (RepoMemoryEstimate / AllRepoMemoryEstimates)
//     are capabilities specific to in-memory storage. Disk and remote backends may
//     return computable reference values; callers should treat the results as
//     reference only.
//
//  3. ResolveMutex — the resolution mutex.
//     Returns the global mutex held by the storage backend. Cross-repo, temporal,
//     and external resolvers share this mutex to ensure that **edge relation
//     modifications** and incremental index rewrites execute serially, preventing
//     concurrent data corruption. All storage backends must implement this
//     cooperative locking mechanism: the in-memory version reuses the graph's
//     global lock, while the disk backend provides its own dedicated write lock.
//     The lock is owned by the storage backend; callers must **never unlock it**
//     after obtaining it.
type Store interface {
	// All read operations exposed through Store are context-aware. This keeps
	// parser and resolver callers on the same cancellation/error contract as
	// GraphQuery while write operations remain synchronous.
	ContextReadPort

	// ========== Data Write / Modify Methods ==========

	// AddNode adds a single node.
	AddNode(n *basetypes.Node)

	// AddBatch adds nodes and edge relations in bulk.
	AddBatch(nodes []*basetypes.Node, edges []*basetypes.Edge)

	// AddEdge adds a single edge relation.
	AddEdge(e *basetypes.Edge)

	// SetEdgeProvenance updates the resolution origin level of a single edge;
	// returns whether an actual change occurred.
	SetEdgeProvenance(e *basetypes.Edge, newOrigin string) bool

	// PersistEdgeAttributes persists mutable attributes for an existing edge.
	PersistEdgeAttributes(e *basetypes.Edge)

	// ReindexEdge re-indexes a single edge: synchronously updates the index
	// when the target node changes.
	ReindexEdge(e *basetypes.Edge, oldTo string)

	// ReindexEdges re-indexes edges in bulk (batch version of the single-edge
	// operation). The disk backend can merge transactions to reduce per-call
	// overhead; the in-memory backend simply loops. A single parser pass may
	// modify tens of thousands of edges, so the disk backend must rely on the
	// batch interface for performance. Caller rule: modify the Edge's internal
	// fields first, then pass it to the interface; the interface reads the
	// modified state to update the index.
	ReindexEdges(batch []EdgeReindex)

	// SetEdgeProvenanceBatch updates the resolution origin of multiple edges in
	// bulk; returns the number of edges that actually changed.
	SetEdgeProvenanceBatch(batch []EdgeProvenanceUpdate) (changed int)

	// RemoveEdge deletes the edge relation with the specified source, target,
	// and type; returns whether the deletion succeeded.
	RemoveEdge(from, to string, kind basetypes.EdgeKind) bool

	// EvictFile evicts data by file: clears all nodes and edges under the given
	// file; returns the count of removed nodes and edges.
	EvictFile(filePath string) (nodesRemoved, edgesRemoved int)

	// EvictRepo evicts data by repo: clears all data for the entire repo;
	// returns the count of removed nodes and edges.
	EvictRepo(repoPrefix string) (nodesRemoved, edgesRemoved int)

	// ========== Single-Point Exact Query ==========

	// GetNode queries a single node by its ID.
	GetNode(id string) *basetypes.Node

	// GetNodeByQualName queries a node by its fully qualified name.
	GetNodeByQualName(qualName string) *basetypes.Node

	// GetNodesByQualNames queries nodes by their fully qualified names in bulk,
	// returning a map (qualName → node). Optimizes the import resolution scenario:
	// the disk backend has no index on this field, so single queries are slow;
	// batch queries can be merged into a single scan.
	GetNodesByQualNames(qualNames []string) map[string]*basetypes.Node

	// ========== Name / Namespace Fuzzy / Range Query ==========

	// FindNodesByName finds all nodes with the given name (across all repos).
	FindNodesByName(name string) []*basetypes.Node

	// FindNodesByNameInRepo finds nodes by name within the specified repo.
	FindNodesByNameInRepo(name, repoPrefix string) []*basetypes.Node

	// FindNodesByNameContaining performs a fuzzy match: finds nodes whose name
	// contains the given substring (case-insensitive). The filter logic is pushed
	// down to the storage layer to avoid loading all data first; supports massive
	// symbol scenarios. limit: maximum number of results; 0 means no limit. Return
	// order is determined by the storage implementation; callers needing sorted
	// results should sort them themselves.
	FindNodesByNameContaining(substr string, limit int) []*basetypes.Node

	// GetFileNodes queries all nodes within the specified file.
	GetFileNodes(filePath string) []*basetypes.Node

	// GetRepoNodes queries all nodes within the specified repo.
	GetRepoNodes(repoPrefix string) []*basetypes.Node

	// ========== Edge Relation Adjacency Query (In-Edge / Out-Edge) ==========

	// GetOutEdges queries all out-edges of the specified node (this node actively
	// references/calls other nodes).
	GetOutEdges(nodeID string) []*basetypes.Edge

	// GetInEdges queries all in-edges of the specified node (other nodes
	// reference/call this node).
	GetInEdges(nodeID string) []*basetypes.Edge

	// GetInEdgesByNodeIDs queries all in-edges for a set of nodes in a single
	// network/storage interaction, reducing round trips.
	GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge

	// GetOutEdgesByNodeIDs queries all out-edges for a set of nodes, optimized
	// for batch traversal scenarios.
	GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge

	// GetRepoEdges queries all edges under the specified repo (based on the
	// source node's repo). Equivalent to iterating all nodes in the repo and
	// collecting their out-edges, but encapsulated as a single query that greatly
	// improves disk backend performance. Returns no data when the repo prefix is
	// empty; nodes without an assigned repo cannot be queried through this method.
	GetRepoEdges(repoPrefix string) []*basetypes.Edge

	// ========== Full Bulk Read ==========

	// AllNodes returns all nodes globally.
	AllNodes() []*basetypes.Node

	// AllEdges returns all edges globally.
	AllEdges() []*basetypes.Edge

	// ========== Conditional Iteration Query (Filter Pushdown, High Performance) ==========
	// Replaces the traditional "load all then iterate and filter" pattern by
	// pushing query conditions down to the storage layer. The in-memory backend
	// traverses internal categorized buckets; the disk backend uses dedicated
	// indexes to load only matching data. Each parser pass performs multiple full
	// scans and discards over 99% of data; the conditional iteration interface
	// significantly reduces time. Iterators support early termination: iteration
	// stops immediately when the consumer returns false.

	// EdgesByKind iterates over all edges matching the given edge type.
	EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge]

	// NodesByKind iterates over all nodes matching the given node type.
	NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node]

	// EdgesWithUnresolvedTarget iterates over all edges whose target is
	// unresolved (To prefix is "UNRS::"). Core interface for the parser's main
	// loop; the disk backend relies on index range scans without needing to
	// traverse the full table.
	EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge]

	// ========== Batch Single-Point Query (High-Concurrency Optimization) ==========
	// The parser generates a large number of single-point queries; the disk
	// backend has high per-query latency. Batch interfaces merge many individual
	// requests, significantly reducing latency.

	// GetNodesByIDs queries nodes by their IDs in bulk, returning a map (ID → node).
	// Non-existent IDs are automatically omitted (no nil values); duplicate IDs
	// in the input are automatically deduplicated.
	GetNodesByIDs(ids []string) map[string]*basetypes.Node

	// FindNodesByNames queries nodes by their names in bulk, returning a map
	// (name → list of same-named nodes). Names with no matches are automatically
	// omitted; used by the parser for batch preloading of name indexes.
	FindNodesByNames(names []string) map[string][]*basetypes.Node

	// ========== Count & Statistics ==========

	// NodeCount returns the total number of nodes globally.
	NodeCount() int

	// EdgeCount returns the total number of edges globally.
	EdgeCount() int

	// Stats returns global graph statistics.
	Stats() GraphStats

	// RepoStats returns independent statistics for all repos.
	RepoStats() map[string]GraphStats

	// RepoPrefixes returns the list of all repo prefixes.
	RepoPrefixes() []string

	// ========== Resolution Provenance Verification ==========

	// EdgeIdentityRevisions returns the total number of edge identity revisions.
	EdgeIdentityRevisions() int

	// VerifyEdgeIdentities verifies the integrity of all edge identity data.
	VerifyEdgeIdentities() error

	// ========== Memory Usage Estimation (Reference Value, In-Memory Storage Only) ==========

	// RepoMemoryEstimate estimates the memory usage of a single repo.
	RepoMemoryEstimate(repoPrefix string) estimate.RepoMemoryEstimate

	// AllRepoMemoryEstimates estimates the memory usage of all repos.
	AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate

	// ========== Concurrency Cooperative Lock ==========

	// ResolveMutex returns the resolution-specific mutex, used to serialize edge
	// modifications, index rewrites, and similar operations.
	ResolveMutex() *sync.Mutex
}
