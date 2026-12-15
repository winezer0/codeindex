package graph_store

import (
	"context"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// NodeQuery describes a storage-level node search. Empty filters are ignored;
// Limit zero means no limit and Offset is clamped to zero by implementations.
type NodeQuery struct {
	IdentityOnly bool     // Return catalog identities without metadata, access facts or diagnostic bodies.
	Names        []string // Exact, case-sensitive symbol names.
	QualNames    []string // Exact, case-sensitive qualified identities.
	Text         string   // Literal case-insensitive substring against ID, name, qualified name or file path.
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

const edgeQueryOrderFormat = "%s\x00%s\x00%s\x00%s\x00%020d\x00%020d\x00%s\x00%s\x00%s\x00%s"

// EdgeQueryOrderKey matches SQL catalog order and distinguishes overlay binding occurrences.
func EdgeQueryOrderKey(edge *basetypes.Edge) string {
	key := basetypes.EdgeKeyOf(edge)
	return fmt.Sprintf(edgeQueryOrderFormat, edge.From, edge.To, edge.Kind, edge.SourceFile,
		edge.Line, edge.SourceCol, edge.Alias, key.ArgCount, key.RelationIdentity, basetypes.EdgeOverlayIdentity(edge))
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
