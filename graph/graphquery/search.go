package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// NewDefaultQueryEngine creates an engine with route and method dispatch projections enabled by policy.
func NewDefaultQueryEngine(reader graph_store.Reader) *QueryEngine {
	return NewQueryEngine(reader, NewRouteProjector(reader), NewDispatchProjector(reader))
}

// QueryForward finds bounded paths starting at source nodes.
func (e *QueryEngine) QueryForward(ctx context.Context, sources []string, policy Policy) QueryResult {
	return e.Query(ctx, QueryRequest{Starts: sources, Direction: DirectionForward, Policy: policy})
}

// QueryReverse finds bounded paths that can reach sink nodes and returns them in source-to-sink order.
func (e *QueryEngine) QueryReverse(ctx context.Context, sinks []string, policy Policy) QueryResult {
	return e.Query(ctx, QueryRequest{Starts: sinks, Direction: DirectionReverse, Policy: policy})
}

// QueryBetween finds paths between source and sink nodes using bidirectional traversal.
func (e *QueryEngine) QueryBetween(ctx context.Context, sources, sinks []string, policy Policy) QueryResult {
	return e.Query(ctx, QueryRequest{Starts: sources, Targets: sinks, Direction: DirectionBidirectional, Policy: policy})
}

// Query executes a forward, reverse, or bidirectional graph query.
func (e *QueryEngine) Query(ctx context.Context, request QueryRequest) QueryResult {
	if e == nil || e.view == nil {
		return QueryResult{}
	}
	policy := normalizePolicy(request.Policy)
	switch request.Direction {
	case DirectionReverse:
		return e.reverse(ctx, request.Starts, request.Targets, policy)
	case DirectionBidirectional:
		return e.bidirectional(ctx, request.Starts, request.Targets, policy)
	default:
		return e.forward(ctx, request.Starts, request.Targets, policy)
	}
}

// QueryEngine performs bounded traversal over a GraphView.
type QueryEngine struct {
	view *GraphView
}

// NewQueryEngine creates a query engine over an existing graph reader and projections.
func NewQueryEngine(reader graph_store.Reader, projectors ...Projector) *QueryEngine {
	return &QueryEngine{view: NewGraphView(reader, projectors...)}
}
