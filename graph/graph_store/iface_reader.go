package graph_store

import (
	"context"
	"errors"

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
	ContextNodeReader
	ContextEdgeReader
	ContextSnapshotReader
}

// ContextQueryReader is the strict graph-read contract consumed by GraphQuery.
// It deliberately contains no synchronous or compatibility methods.
type ContextQueryReader interface {
	ContextGraphReader
}

// ContextReader is the complete cancellation-aware read surface used by
// query, resolver, and other application modules. Every graph read goes
// through this contract; composition roots provide the initial context.
type ContextReader interface {
	ContextGraphReader
	ContextStatsReader
	ContextProjectionRevisionReader
	GetNodeByQualNameContext(context.Context, string) (*basetypes.Node, error)
	GetNodesByQualNamesContext(context.Context, []string) (map[string]*basetypes.Node, error)
	FindNodesByNameContext(context.Context, string) ([]*basetypes.Node, error)
	FindNodesByNameInRepoContext(context.Context, string, string) ([]*basetypes.Node, error)
	FindNodesByNameContainingContext(context.Context, string, int) ([]*basetypes.Node, error)
	FindNodesByNamesContext(context.Context, []string) (map[string][]*basetypes.Node, error)
	GetFileNodesContext(context.Context, string) ([]*basetypes.Node, error)
	GetRepoNodesContext(context.Context, string) ([]*basetypes.Node, error)
	RepoPrefixesContext(context.Context) ([]string, error)
	GetRepoEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
	NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
	EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error)
	EdgesWithUnresolvedTargetContext(context.Context) ([]*basetypes.Edge, error)
	NodeCountContext(context.Context) (int, error)
	EdgeCountContext(context.Context) (int, error)
	EdgeIdentityRevisionsContext(context.Context) (int, error)
	VerifyEdgeIdentitiesContext(context.Context) error
}

// ContextReadSessionProvider executes multiple reads against one consistent
// backend snapshot and closes the reader when the callback returns.
type ContextReadSessionProvider interface {
	WithContextReadSession(context.Context, func(ContextReader) error) error
}

// RequireContextQueryReader validates the strict query-reader contract.
func RequireContextQueryReader(reader ContextQueryReader) (ContextQueryReader, error) {
	if reader == nil {
		return nil, ErrContextReaderUnavailable
	}
	return reader, nil
}

// ContextProjectionReader is the narrow contract needed to build graph
// projections from nodes and full edge snapshots.
type ContextProjectionReader interface {
	ContextNodeReader
	ContextSnapshotReader
}

// ContextProjectionSnapshotReader provides the atomic node/edge input used to
// build a graph projection.
type ContextProjectionSnapshotReader interface {
	ProjectionInputsContext(context.Context) ([]*basetypes.Node, []*basetypes.Edge, error)
}

// ContextProjectionRevisionReader exposes the mutation revision bound to a
// projection snapshot for cache identity and diagnostics.
type ContextProjectionRevisionReader interface {
	ProjectionRevisionContext(context.Context) (uint64, error)
}

// ErrContextReaderUnavailable identifies a backend that cannot honor
// cancellation or return backend read errors through the context contract.
var ErrContextReaderUnavailable = errors.New("graph store: context reader unavailable")

// ErrContextReadSessionClosed identifies a reader used after its callback ended.
var ErrContextReadSessionClosed = errors.New("graph store: context read session closed")

// ErrNilContext identifies an operation invoked without a caller context.
var ErrNilContext = errors.New("graph store: nil context")
