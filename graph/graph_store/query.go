package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// NodeQuery describes a storage-level node search. Empty filters are ignored;
// Limit zero means no limit and Offset is clamped to zero by implementations.
type NodeQuery struct {
	Text         string // Case-insensitive fuzzy match against node ID.
	Kinds        []string
	Languages    []string
	Packages     []string
	RepoPrefixes []string
	WorkspaceIDs []string
	ProjectIDs   []string
	ScopeIDs     []string
	UnitIDs      []string
	FilePaths    []string
	Limit        int
	Offset       int
}

// ContextNodeQueryReader is the cancellable capability for pushing structured
// node filtering and pagination into the storage backend.
type ContextNodeQueryReader interface {
	QueryNodesContext(context.Context, NodeQuery) ([]*basetypes.Node, error)
}

// EdgeQuery describes a storage-level persisted-edge search.
type EdgeQuery struct {
	Text         string
	Kinds        []basetypes.EdgeKind
	FromIDs      []string
	ToIDs        []string
	Packages     []string
	RepoPrefixes []string
	WorkspaceIDs []string
	ProjectIDs   []string
	ScopeIDs     []string
	Limit        int
	Offset       int
}

// ContextEdgeQueryReader pushes persisted-edge filtering and pagination into a backend.
type ContextEdgeQueryReader interface {
	QueryEdgesContext(context.Context, EdgeQuery) ([]*basetypes.Edge, error)
}

// ContextStructuredQueryReader combines strict graph reads with structured query pushdown.
type ContextStructuredQueryReader interface {
	ContextQueryReader
	ContextNodeQueryReader
	ContextEdgeQueryReader
}

// ContextStatsQueryReader pushes filtered aggregate statistics into a backend.
type ContextStatsQueryReader interface {
	StatsQueryContext(context.Context, NodeQuery) (GraphStats, error)
}

// ContextEdgeQualityStatsReader returns exact aggregate persisted-edge quality counts.
type ContextEdgeQualityStatsReader interface {
	EdgeQualityStatsQueryContext(context.Context, EdgeQuery) (EdgeQualityStats, error)
}
