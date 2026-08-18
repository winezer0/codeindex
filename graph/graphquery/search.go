package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// NewContextQueryEngine builds the complete default query engine under ctx.
func NewContextQueryEngine(ctx context.Context, reader graph_store.ContextQueryReader) (*QueryEngine, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	contextReader, err := graph_store.RequireContextQueryReader(reader)
	if err != nil {
		return nil, err
	}
	route := NewContextRouteProjector(contextReader)
	dispatch, err := NewContextDispatchProjector(ctx, contextReader)
	if err != nil {
		return nil, err
	}
	return newContextQueryEngine(contextReader, route, dispatch, NewContextDerivedProjector(contextReader)), nil
}

// NewContextQueryEngineWithContext is retained for source compatibility.
// Deprecated: use NewContextQueryEngine.
func NewContextQueryEngineWithContext(ctx context.Context, reader graph_store.ContextQueryReader) (*QueryEngine, error) {
	return NewContextQueryEngine(ctx, reader)
}

// executeQuery performs a directional graph query using the context-aware reader.
func (e *QueryEngine) executeQuery(ctx context.Context, request QueryRequest) QueryResult {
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
	if request.Policy.ShadowCompare {
		legacyPolicy := policy
		legacyPolicy.Profile = ""
		legacyPolicy.IncludeRoutes = false
		legacyPolicy.IncludeDispatch = false
		legacyPolicy.DisableProjections = true
		legacy := e.executeTraversal(ctx, request, legacyPolicy)
		if !sameQuerySemantics(result, legacy) {
			result.Diagnostics = append(result.Diagnostics, QueryDiagnostic{
				Code: "projection_shadow_mismatch", Message: "query projection differs from persisted legacy edges", Count: 1,
			})
		}
	}
	result.Diagnostics = append(policyDiagnostics(policy), result.Diagnostics...)
	result.Stats.ExpandedEdgeKinds = len(expandedKinds(policy))
	result.Stats.ProjectionInputs = e.projectionInputs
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

func sameQuerySemantics(left, right QueryResult) bool {
	return left.Truncated == right.Truncated &&
		sameStrings(left.Reachable, right.Reachable) &&
		sameGaps(left.Gaps, right.Gaps) &&
		samePathSemantics(left.Paths, right.Paths)
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	counts := make(map[string]int, len(left))
	for _, value := range left {
		counts[value]++
	}
	for _, value := range right {
		if counts[value] == 0 {
			return false
		}
		counts[value]--
	}
	return true
}

func sameGaps(left, right []QueryGap) bool {
	if len(left) != len(right) {
		return false
	}
	counts := make(map[QueryGap]int, len(left))
	for _, gap := range left {
		counts[gap]++
	}
	for _, gap := range right {
		if counts[gap] == 0 {
			return false
		}
		counts[gap]--
	}
	return true
}

func (e *QueryEngine) executeTraversal(ctx context.Context, request QueryRequest, policy Policy) QueryResult {
	switch request.Direction {
	case DirectionReverse:
		return e.reverse(ctx, request.Starts, request.Targets, policy)
	case DirectionBidirectional:
		return e.bidirectional(ctx, request.Starts, request.Targets, policy)
	default:
		return e.forward(ctx, request.Starts, request.Targets, policy)
	}
}

func samePathSemantics(left, right []Path) bool {
	if len(left) != len(right) {
		return false
	}
	keys := func(paths []Path) map[string]struct{} {
		result := make(map[string]struct{}, len(paths))
		for _, path := range paths {
			key := ""
			for _, edge := range path.Edges {
				if edge != nil {
					key += edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x01"
				}
			}
			result[key] = struct{}{}
		}
		return result
	}
	l, r := keys(left), keys(right)
	for key := range l {
		if _, ok := r[key]; !ok {
			return false
		}
	}
	return true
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

// QueryContext executes a directional graph query and propagates backend and
// cancellation errors instead of turning them into an empty traversal.
func (e *QueryEngine) QueryContext(ctx context.Context, request QueryRequest) (QueryResult, error) {
	result := e.executeQuery(ctx, request)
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
	view             *GraphView
	projectionInputs int
}

func newContextQueryEngine(reader graph_store.ContextQueryReader, projectors ...ContextProjector) *QueryEngine {
	inputs := 0
	for _, projector := range projectors {
		if dispatch, ok := projector.(*DispatchProjector); ok {
			inputs += dispatch.InputCount()
		}
	}
	return &QueryEngine{view: NewContextGraphView(reader, projectors...), projectionInputs: inputs}
}
