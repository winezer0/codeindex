package graph_store

import (
	"context"
	"errors"
	"iter"

	"github.com/winezer0/parser/basetypes"
)

// ContextNodeReader provides context-aware node lookups.
type ContextNodeReader interface {
	GetNodeContext(context.Context, string) (*basetypes.Node, error)
	GetNodesByIDsContext(context.Context, []string) (map[string]*basetypes.Node, error)
}

// ContextEdgeReader provides context-aware adjacency lookups.
type ContextEdgeReader interface {
	GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
	GetInEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
	GetOutEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error)
	GetInEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error)
}

// ContextReader is the lower-level node and adjacency contract.
type ContextReader interface {
	ContextNodeReader
	ContextEdgeReader
}

// ContextSnapshotReader provides context-aware full graph snapshots.
type ContextSnapshotReader interface {
	AllNodesContext(context.Context) ([]*basetypes.Node, error)
	AllEdgesContext(context.Context) ([]*basetypes.Edge, error)
}

// ContextStatsReader provides context-aware graph statistics.
type ContextStatsReader interface {
	StatsContext(context.Context) (GraphStats, error)
	RepoStatsContext(context.Context) (map[string]GraphStats, error)
}

// ContextGraphReader combines node, adjacency, and snapshot reads needed by
// graph-level resolution without requiring statistics.
type ContextGraphReader interface {
	ContextReader
	ContextSnapshotReader
}

// ContextQueryReader is the minimal graph-read contract consumed by the
// context-aware query engine. It deliberately does not embed Reader, so the
// production query path cannot silently fall back to synchronous methods.
type ContextQueryReader interface {
	ContextGraphReader
}

// RequireContextQueryReader makes the GraphQuery boundary independent from
// the legacy Reader interface. The any input keeps compatibility constructors
// able to report ErrContextReaderUnavailable for old readers.
func RequireContextQueryReader(reader any) (ContextQueryReader, error) {
	if reader == nil {
		return nil, ErrContextReaderUnavailable
	}
	contextReader, ok := reader.(ContextQueryReader)
	if !ok {
		return nil, ErrContextReaderUnavailable
	}
	return contextReader, nil
}

// ContextProjectionReader is the narrow contract needed to build graph
// projections from nodes and full edge snapshots.
type ContextProjectionReader interface {
	ContextNodeReader
	ContextSnapshotReader
}

// ContextProjectionSnapshotReader provides the atomic node/edge input used to
// build a graph projection. Persistent readers should implement this when the
// backend can guarantee that both collections come from one read snapshot.
// Callers may fall back to ContextProjectionReader for readers without this
// stronger capability.
type ContextProjectionSnapshotReader interface {
	ProjectionInputsContext(context.Context) ([]*basetypes.Node, []*basetypes.Edge, error)
}

// ContextReaderV2 is the legacy complete context-aware contract. It embeds
// Reader for compatibility with adapters that have not yet separated their
// synchronous surface. New GraphQuery code must depend on ContextQueryReader.
type ContextReaderV2 interface {
	Reader
	ContextGraphReader
	ContextStatsReader
}

// ErrContextReaderUnavailable identifies a legacy Reader that cannot honor
// cancellation or return backend read errors through the context contract.
var ErrContextReaderUnavailable = errors.New("graph store: context reader unavailable")

// RequireContextReader makes the context-aware migration boundary explicit.
// New query paths should fail closed instead of silently falling back to
// synchronous Reader methods.
func RequireContextReader(reader Reader) (ContextReader, error) {
	if reader == nil {
		return nil, ErrContextReaderUnavailable
	}
	contextReader, ok := reader.(ContextReader)
	if !ok {
		return nil, ErrContextReaderUnavailable
	}
	return contextReader, nil
}

// RequireContextReaderV2 makes the complete context-aware query boundary
// explicit. Callers must not silently fall back to synchronous Reader methods.
func RequireContextReaderV2(reader Reader) (ContextReaderV2, error) {
	if reader == nil {
		return nil, ErrContextReaderUnavailable
	}
	contextReader, ok := reader.(ContextReaderV2)
	if !ok {
		return nil, ErrContextReaderUnavailable
	}
	return contextReader, nil
}

// EdgeQueryReader is the optional read-only capability for bounded edge-kind
// iteration. It is kept separate from Reader so lightweight overlay readers can
// implement the core adjacency contract without materializing global edge scans.
type EdgeQueryReader interface {
	EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge]
}

// Reader is the read-only interface contract for graph data.
// All graph data consumers (query engines, MCP tools, static analyzers, symbol
// resolvers, etc.) rely on this interface to read data. *Graph natively implements
// this interface; OverlaidView (overlay view) is built on top of a base Reader plus
// a session-level temporary overlay, providing a **non-mutating shadow view** for
// editor buffer queries.
//
// Note: **write operations** such as adding/removing nodes/edges, file eviction,
// and edge re-indexing are defined only on *Graph and are not part of this read-only
// interface. Only the indexer and resolver perform data modifications; all other
// components use read-only queries. All read logic goes through Reader, allowing
// upper-layer calls to transparently switch between the native view and the
// temporary overlay view.
//
// If new read methods are added to *Graph in the future, they must be added to this
// interface simultaneously. Keeping the interface and implementation consistent
// ensures that upper-layer tools remain compatible with both the base view and the
// overlay view.
type Reader interface {
	// ------------- Node Identity Query -------------
	// GetNode queries a single node by its unique ID.
	GetNode(id string) *basetypes.Node
	// GetNodeByQualName queries a node by its fully qualified name.
	GetNodeByQualName(qualName string) *basetypes.Node
	// FindNodesByName finds all nodes matching the given short name exactly.
	FindNodesByName(name string) []*basetypes.Node

	// FindNodesByNameContaining performs a fuzzy query: finds nodes whose name
	// contains the specified substring (case-insensitive). The disk backend can push
	// the filter logic down to the storage layer, returning only matching results and
	// avoiding loading all nodes. The old approach loaded all nodes first then
	// filtered in memory, which performed poorly with large data volumes. limit
	// restricts the number of results; 0 means no limit.
	FindNodesByNameContaining(substr string, limit int) []*basetypes.Node

	// GetNodesByIDs queries nodes by their IDs in bulk (batch version of GetNode).
	// The disk backend can merge N single-point queries into a single batch query,
	// which is critical for hot retrieval paths that load 60+ candidate nodes at once.
	// The in-memory backend still loops over single-point queries, with overhead
	// equivalent to a hand-written loop. The result map automatically omits
	// non-existent IDs (no nil values); duplicate IDs in the input are automatically
	// deduplicated.
	GetNodesByIDs(ids []string) map[string]*basetypes.Node

	// ------------- File / Repo Scope Query -------------
	// GetFileNodes queries all nodes within a single file.
	GetFileNodes(filePath string) []*basetypes.Node
	// GetRepoNodes queries all nodes within the specified repo.
	GetRepoNodes(repoPrefix string) []*basetypes.Node
	// RepoPrefixes returns the list of all repository prefixes.
	RepoPrefixes() []string

	// ------------- Single-Node In-Edge / Out-Edge Query -------------
	// GetOutEdges queries all out-edges of the specified node.
	GetOutEdges(nodeID string) []*basetypes.Edge
	// GetInEdges queries all in-edges of the specified node.
	GetInEdges(nodeID string) []*basetypes.Edge

	// GetInEdgesByNodeIDs / GetOutEdgesByNodeIDs query in-edges and out-edges for
	// multiple nodes in bulk. The disk backend merges multiple single-node queries
	// via IN conditions, drastically reducing network/IO round trips. The in-memory
	// backend is equivalent to iterating node by node with no extra concurrency
	// optimization. Optimization benefit: reduces ~150 round trips per query in
	// retrieval scenarios to fewer than 4. When a node does not exist, the
	// corresponding value is an empty slice that upper layers can iterate directly
	// without additional nil checks.
	GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge
	GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge

	// ------------- Full Traversal Interface (for global analyzers) -------------
	// AllNodes returns all nodes in the entire graph.
	AllNodes() []*basetypes.Node
	// AllEdges returns all edges in the entire graph.
	AllEdges() []*basetypes.Edge
	// NodesByKind streams nodes matching the supplied kind.
	NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node]

	// ------------- Statistics & Metrics Interface -------------
	// NodeCount returns the total number of nodes in the entire graph.
	NodeCount() int
	// EdgeCount returns the total number of edges in the entire graph.
	EdgeCount() int
	// EdgeIdentityRevisions counts the number of edge identity changes that carry
	// provenance information.
	EdgeIdentityRevisions() int
	// Stats returns the overall runtime statistics for the entire graph.
	Stats() GraphStats
	// RepoStats returns statistics grouped by repo dimension.
	RepoStats() map[string]GraphStats
}
