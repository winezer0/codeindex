package graph_store

import (
	"context"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// UnresolvedCallSnapshotReader can capture only the detached working calls
// needed by cross-repository resolution without building a full read graph.
type UnresolvedCallSnapshotReader interface {
	SnapshotUnresolvedCallsContext(context.Context) ([]*basetypes.Edge, error)
}

// ReadUnresolvedCallSnapshot preserves the backend read transaction when a
// narrow snapshot is unavailable. Returned edges are independently writable.
func ReadUnresolvedCallSnapshot(ctx context.Context, graph ContextGraphWriter) ([]*basetypes.Edge, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if backend, ok := graph.(UnresolvedCallSnapshotReader); ok {
		return backend.SnapshotUnresolvedCallsContext(ctx)
	}
	var result []*basetypes.Edge
	build := func(reader ContextReader) error {
		edges, err := ReadAllEdgesStrict(ctx, reader)
		if err != nil {
			return err
		}
		for _, edge := range edges {
			if err := ctx.Err(); err != nil {
				return err
			}
			if IsUnresolvedCallFact(edge) {
				result = append(result, CloneEdge(edge))
			}
		}
		return nil
	}
	if provider, ok := graph.(ContextReadSessionProvider); ok {
		if err := provider.WithContextReadSession(ctx, build); err != nil {
			return nil, err
		}
		return result, nil
	}
	if err := build(graph); err != nil {
		return nil, err
	}
	return result, nil
}

// IsUnresolvedCallFact identifies an existing unresolved call without
// reclassifying malformed or opaque target identities.
func IsUnresolvedCallFact(edge *basetypes.Edge) bool {
	return edge != nil && edge.Kind == basetypes.EdgeCalls && repoutils.IsUnresolvedEdgeTarget(edge)
}
