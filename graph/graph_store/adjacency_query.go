package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// AdjacencyQuery selects complete raw edges by endpoint and exact kind, without scope or pagination.
// Empty Kinds means all kinds. Incoming selects To instead of From as the endpoint.
type AdjacencyQuery struct {
	NodeIDs  []string
	Kinds    []basetypes.EdgeKind
	Incoming bool
}

// ContextAdjacencyQueryReader supports indexed raw adjacency selection without catalog scans or joins.
// It preserves full edge evidence and errors for every selected row. Other readers use ordinary batches.
type ContextAdjacencyQueryReader interface {
	QueryAdjacencyContext(context.Context, AdjacencyQuery) (map[string][]*basetypes.Edge, error)
}

// ReadAdjacencyStrict borrows optional indexed filtering without changing fallback reader semantics.
func ReadAdjacencyStrict(ctx context.Context, reader ContextEdgeReader, query AdjacencyQuery) (map[string][]*basetypes.Edge, error) {
	if selected, ok := reader.(ContextAdjacencyQueryReader); ok && len(query.Kinds) > 0 {
		rows, err := selected.QueryAdjacencyContext(ctx, query)
		return checkedEdgeMap(rows, err)
	}
	if query.Incoming {
		return ReadInEdgesByNodeIDsStrict(ctx, reader, query.NodeIDs)
	}
	return ReadOutEdgesByNodeIDsStrict(ctx, reader, query.NodeIDs)
}
