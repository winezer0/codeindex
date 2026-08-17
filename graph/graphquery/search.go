package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// NewDefaultQueryEngine creates an engine with route and method dispatch
// projections enabled by policy.
//
// Deprecated: use NewDefaultContextQueryEngine for production queries. This
// constructor remains for legacy adapters and unit tests.
func NewDefaultQueryEngine(reader graph_store.Reader) *QueryEngine {
	return NewQueryEngine(reader, NewRouteProjector(reader), NewDispatchProjector(reader))
}

// NewDefaultContextQueryEngine creates a compatibility query engine from an
// arbitrary reader value.
// Deprecated: use NewContextQueryEngineWithContext with ContextQueryReader.
func NewDefaultContextQueryEngine(reader any) (*QueryEngine, error) {
	return NewDefaultContextQueryEngineWithContext(context.Background(), reader)
}

// NewDefaultContextQueryEngineWithContext builds a compatibility query engine
// after validating the context reader at runtime.
// Deprecated: use NewContextQueryEngineWithContext with ContextQueryReader.
func NewDefaultContextQueryEngineWithContext(ctx context.Context, reader any) (*QueryEngine, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	contextReader, err := graph_store.RequireContextQueryReader(reader)
	if err != nil {
		return nil, err
	}
	return NewContextQueryEngineWithContext(ctx, contextReader)
}

// NewContextQueryEngineWithContext builds the production query engine from
// the strict context-only reader contract.
func NewContextQueryEngineWithContext(ctx context.Context, reader graph_store.ContextQueryReader) (*QueryEngine, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if reader == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	route := NewContextRouteProjector(reader)
	dispatch, err := NewContextDispatchProjector(ctx, reader)
	if err != nil {
		return nil, err
	}
	return NewContextQueryEngine(reader, route, dispatch), nil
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
	var result QueryResult
	switch request.Direction {
	case DirectionReverse:
		result = e.reverse(ctx, request.Starts, request.Targets, policy)
	case DirectionBidirectional:
		result = e.bidirectional(ctx, request.Starts, request.Targets, policy)
	default:
		result = e.forward(ctx, request.Starts, request.Targets, policy)
	}
	result.Diagnostics = append(policyDiagnostics(policy), result.Diagnostics...)
	result.Stats.ExpandedEdgeKinds = len(expandedKinds(policy))
	result.Stats.VisitedStates = result.Visited
	if result.Truncated {
		code := "truncated"
		message := "query traversal was bounded"
		switch {
		case cancelled(ctx):
			code, message = diagnosticCancelled, "query context was cancelled"
		case result.Visited >= policy.MaxStates:
			code, message = diagnosticStates, "query state budget was exhausted"
		case len(result.Paths) >= policy.MaxPaths:
			code, message = "path_budget", "query path budget was exhausted"
		case result.Stats.MaxFanout > policy.MaxFanout:
			code, message = diagnosticFanout, "query fan-out budget was exhausted"
		}
		result.Stats.TruncationReasons = append(result.Stats.TruncationReasons, code)
		result.Diagnostics = append(result.Diagnostics, QueryDiagnostic{Code: code, Message: message, Count: 1})
		result.Gaps = appendQueryGap(result.Gaps, QueryGap{
			Code: code, From: firstQueryID(request.Starts), To: firstQueryID(request.Targets),
			Truncated: true, LowerBound: policy.MaxDepth + 1,
		})
	}
	if len(result.Paths) == 0 && !result.Truncated && len(request.Targets) > 0 {
		result.Gaps = appendQueryGap(result.Gaps, QueryGap{
			Code: "no_path", From: firstQueryID(request.Starts), To: firstQueryID(request.Targets),
		})
	}
	return result
}

func firstQueryID(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func appendQueryGap(gaps []QueryGap, gap QueryGap) []QueryGap {
	for _, existing := range gaps {
		if existing.Code == gap.Code && existing.From == gap.From && existing.To == gap.To && existing.Kind == gap.Kind {
			return gaps
		}
	}
	return append(gaps, gap)
}

// QueryContext is the error-propagating form of Query. It preserves backend
// and cancellation errors instead of turning them into an empty traversal.
func (e *QueryEngine) QueryContext(ctx context.Context, request QueryRequest) (QueryResult, error) {
	result := e.Query(ctx, request)
	if result.Error != nil {
		return result, result.Error
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

func expandedKinds(policy Policy) []basetypes.EdgeKind {
	return ExpandedKinds(filterOptions(policy))
}

// QueryEngine performs bounded traversal over a GraphView.
type QueryEngine struct {
	view *GraphView
}

// NewQueryEngine creates a query engine over an existing graph reader and projections.
// Deprecated: use NewContextQueryEngine for production queries.
func NewQueryEngine(reader graph_store.Reader, projectors ...Projector) *QueryEngine {
	return &QueryEngine{view: NewGraphView(reader, projectors...)}
}

// NewContextQueryEngine creates an engine over the complete context-aware
// reader contract. Production callers should use this constructor or
// NewDefaultContextQueryEngine.
func NewContextQueryEngine(reader graph_store.ContextQueryReader, projectors ...Projector) *QueryEngine {
	return &QueryEngine{view: NewContextGraphView(reader, projectors...)}
}
