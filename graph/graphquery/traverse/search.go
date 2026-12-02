package traverse

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

const candidateBudgetMessage = "query candidate budget was exhausted"

// NewEngine builds the complete default query engine under ctx.
func NewEngine(ctx context.Context, reader graph_store.ContextQueryReader) (*Engine, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	contextReader, err := graph_store.RequireContextQueryReader(reader)
	if err != nil {
		return nil, err
	}
	revision := analysiscontract.Current(0)
	if readerWithRevision, ok := contextReader.(graph_store.ContextProjectionRevisionReader); ok {
		revision, err = graph_store.CurrentAnalysisRevision(ctx, readerWithRevision)
		if err != nil {
			return nil, err
		}
	}
	route := newContextRouteHandlerProjector(contextReader)
	dispatch := newLazyMethodDispatchProjector(contextReader, revision)
	return newEngine(contextReader, route, dispatch, newContextDerivedProjector(contextReader)), nil
}

// executeQuery performs a directional graph query using the context-aware reader.
func (e *Engine) executeQuery(ctx context.Context, request QueryRequest) QueryResult {
	if e == nil || e.view == nil {
		return QueryResult{}
	}
	ctx, work := withQueryWorkStats(ctx)
	ctx = context.WithValue(ctx, edgeIdentityCacheKey{}, newEdgeIdentityCache())
	policy := querypolicy.Normalize(request.Policy)
	if policy.Profile == basetypes.FlowTaint {
		ctx = withValueFlowGapCache(ctx, policy.Budget.MaxNodes)
	}
	if err := e.refreshProjectionRevision(ctx, policy); err != nil {
		return QueryResult{Error: err}
	}
	var result QueryResult
	switch request.Direction {
	case querypolicy.DirectionReverse:
		result = e.reverse(ctx, request.Starts, request.Targets, policy)
	case querypolicy.DirectionBidirectional:
		result = e.bidirectional(ctx, request.Starts, request.Targets, policy)
	default:
		result = e.forward(ctx, request.Starts, request.Targets, policy)
	}
	result.Diagnostics = append(policyDiagnostics(policy), result.Diagnostics...)
	result.Stats.ExpandedEdgeKinds = len(expandedKinds(policy))
	result.Stats.ProjectionInputs = e.currentProjectionInputs()
	result.Stats.ReadEdges = work.readEdges
	result.Stats.EvaluatedEdges = work.evaluatedEdges
	result.Stats.MaterializedEdges = work.materializedEdges
	for index := range result.Paths {
		if result.Paths[index].Confidence <= 0 {
			result.Paths[index].Confidence = pathConfidence(result.Paths[index])
		}
		if result.Paths[index].State == "" {
			result.Paths[index].State = derivePathState(result.Paths[index])
		}
	}
	reconcileSourceBindingGaps(&result, policy.Profile)
	for _, code := range e.view.gapCodes {
		result.Gaps = appendQueryGap(result.Gaps, QueryGap{Code: code, Scope: analysiscontract.GapScopeQuery})
	}
	if policy.Profile == basetypes.FlowTaint {
		result.Gaps = structuralCallThroughGaps(result.Gaps, result.Paths)
	}
	result.Truncated = result.Truncated || work.candidateLowerBound > 0
	if result.Truncated {
		code := graphquery.TruncationGeneric
		message := "query traversal was bounded"
		lowerBound := policy.Budget.MaxDepth + 1
		switch {
		case cancelled(ctx):
			code, message = graphquery.TruncationCancelled, "query context was cancelled"
		case work.candidateLowerBound > 0:
			code, message, lowerBound = graphquery.TruncationMaxCandidates, candidateBudgetMessage, work.candidateLowerBound
		case resultDepth(result) >= policy.Budget.MaxDepth:
			code, message = graphquery.TruncationMaxDepth, "query depth budget was exhausted"
		case result.Stats.TraversedEdges >= policy.Budget.MaxEdges:
			code, message = graphquery.TruncationMaxEdges, "query edge budget was exhausted"
		case result.Stats.VisitedStates >= policy.Budget.MaxStates:
			code, message = graphquery.TruncationStateBudget, "query state budget was exhausted"
		case len(result.Paths) >= policy.Budget.MaxPaths:
			code, message = graphquery.TruncationPathBudget, "query path budget was exhausted"
		case result.Stats.MaxFanout > policy.Budget.MaxFanout:
			code, message = graphquery.TruncationFanoutBudget, "query fan-out budget was exhausted"
		}
		result.Stats.TruncationReasons = append(result.Stats.TruncationReasons, code)
		result.Diagnostics = append(result.Diagnostics, QueryDiagnostic{Code: code, Message: message, Count: 1})
		result.Gaps = appendQueryGap(result.Gaps, QueryGap{
			Code: code, Scope: analysiscontract.GapScopeQuery,
			Truncated: true, LowerBound: lowerBound,
		})
	}
	if len(result.Paths) == 0 && !result.Truncated && len(request.Targets) > 0 {
		gap := QueryGap{Code: graphquery.GapNoPath, Scope: analysiscontract.GapScopeQuery}
		if len(request.Starts) == 1 && len(request.Targets) == 1 {
			gap.From, gap.To, gap.Scope = request.Starts[0], request.Targets[0], analysiscontract.GapScopePair
		}
		result.Gaps = appendQueryGap(result.Gaps, gap)
	}
	result.Truncation = Truncation{
		Truncated: result.Truncated, Reasons: append([]string(nil), result.Stats.TruncationReasons...),
		ScannedNodes: result.Visited, ScannedEdges: result.Stats.TraversedEdges, Depth: resultDepth(result),
	}
	return result
}

// resultDepth returns the deepest materialized path in the bounded result.
func resultDepth(result QueryResult) int {
	depth := result.Truncation.Depth
	for _, path := range result.Paths {
		if len(path.Edges) > depth {
			depth = len(path.Edges)
		}
	}
	return depth
}
func derivePathState(path Path) ResolutionState {
	state := querypolicy.StateResolved
	for _, edge := range path.Edges {
		edgeState := ResolutionStateOf(edge)
		if edgeState == querypolicy.StatePotential {
			return querypolicy.StatePotential
		}
		if edgeState == querypolicy.StateUnresolved {
			state = querypolicy.StateUnresolved
		}
	}
	return state
}

type queryGapIdentity struct {
	nature                                               analysiscontract.DiagnosticNature
	diagnostic, code, from, to, breakpoint, prefix, edge string
	scope                                                analysiscontract.GapScope
	kind                                                 basetypes.EdgeKind
	hasEdge                                              bool
}

type queryGapCollection struct {
	values []QueryGap
	seen   map[queryGapIdentity]struct{}
}

// gapIdentity retains the existing evidence identity without ambiguous prefix separators.
func gapIdentity(gap QueryGap) queryGapIdentity {
	key := queryGapIdentity{
		nature:     analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated),
		diagnostic: basetypes.ValueFlowDiagnosticIdentity(gap.Diagnostic), code: gap.Code,
		scope: gap.Scope, from: gap.From, to: gap.To, breakpoint: gap.BreakpointNodeID,
		prefix: queryPrefixIdentity(gap.PrefixNodeIDs), kind: gap.Kind, hasEdge: gap.BoundaryEdge != nil,
	}
	if gap.BoundaryEdge != nil {
		key.edge = basetypes.EdgeOverlayIdentity(gap.BoundaryEdge)
	}
	return key
}

// queryPrefixIdentity reserves the exact encoded size while retaining the existing length-prefixed bytes.
func queryPrefixIdentity(ids []string) string {
	size := 0
	for _, id := range ids {
		size += len(id) + 2 // One decimal digit and the separator are always present.
		for length := len(id); length >= 10; length /= 10 {
			size++
		}
	}
	var prefix strings.Builder
	prefix.Grow(size)
	var digits [20]byte
	for _, id := range ids {
		prefix.Write(strconv.AppendInt(digits[:0], int64(len(id)), 10))
		prefix.WriteByte(':')
		prefix.WriteString(id)
	}
	return prefix.String()
}

// add retains first-observed evidence order with one identity computation per incoming gap.
func (gaps *queryGapCollection) add(gap QueryGap) {
	if gaps.seen == nil {
		gaps.seen = make(map[queryGapIdentity]struct{}, len(gaps.values))
		for _, existing := range gaps.values {
			gaps.seen[gapIdentity(existing)] = struct{}{}
		}
	}
	key := gapIdentity(gap)
	if _, found := gaps.seen[key]; found {
		return
	}
	gaps.seen[key] = struct{}{}
	gaps.values = append(gaps.values, gap)
}

// appendQueryGap applies the same identity to small, isolated additions.
func appendQueryGap(gaps []QueryGap, gap QueryGap) []QueryGap {
	key := gapIdentity(gap)
	for _, existing := range gaps {
		if gapIdentity(existing) == key {
			return gaps
		}
	}
	return append(gaps, gap)
}

// QueryContext executes a directional graph query and propagates backend and
// cancellation errors instead of turning them into an empty traversal.
func (e *Engine) QueryContext(ctx context.Context, request QueryRequest) (QueryResult, error) {
	result := e.executeQuery(ctx, request)
	if result.Error != nil {
		return result, result.Error
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

// OutgoingEdgesContext returns the canonical persisted and projected outgoing edge view.
func (e *Engine) OutgoingEdgesContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if e == nil || e.view == nil {
		return nil, nil
	}
	return e.view.OutgoingContext(ctx, nodeID, policy)
}

// IncomingEdgesContext returns the canonical persisted and projected incoming edge view.
func (e *Engine) IncomingEdgesContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if e == nil || e.view == nil {
		return nil, nil
	}
	return e.view.IncomingContext(ctx, nodeID, policy)
}
func expandedKinds(policy Policy) []basetypes.EdgeKind {
	return ExpandedKinds(filterOptions(policy))
}

// Engine performs bounded traversal over a GraphView.
type Engine struct {
	view             *GraphView
	analysisRevision analysiscontract.Revision
}

type projectionMetadata interface {
	InputCount() int
	AnalysisRevision() analysiscontract.Revision
}

type lazyMethodDispatchProjector struct {
	reader    graph_store.ContextQueryReader
	revision  analysiscontract.Revision
	mu        sync.Mutex
	projector *MethodDispatchProjector
}

func newLazyMethodDispatchProjector(reader graph_store.ContextQueryReader, revision analysiscontract.Revision) *lazyMethodDispatchProjector {
	return &lazyMethodDispatchProjector{reader: reader, revision: revision}
}

func (p *lazyMethodDispatchProjector) Applies(policy Policy) bool {
	return p != nil && policy.IncludeMethodDispatch && policyAllowsProjection(policy, basetypes.EdgeMethodDispatchTo)
}

func (p *lazyMethodDispatchProjector) ensure(ctx context.Context) (*MethodDispatchProjector, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.projector != nil {
		return p.projector, nil
	}
	projector, err := newContextMethodDispatchProjector(ctx, p.reader)
	if err != nil {
		return nil, err
	}
	p.projector = projector
	return projector, nil
}

func (p *lazyMethodDispatchProjector) refresh(ctx context.Context) error {
	reader, ok := p.reader.(graph_store.ContextProjectionRevisionReader)
	if !ok {
		return nil
	}
	projection, err := reader.ProjectionRevisionContext(ctx)
	if err != nil {
		return err
	}
	revision := analysiscontract.Current(projection)
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.revision.Equal(revision) {
		p.revision = revision
		p.projector = nil
	}
	return nil
}

func (p *lazyMethodDispatchProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.OutgoingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

func (p *lazyMethodDispatchProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.IncomingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

func (p *lazyMethodDispatchProjector) OutgoingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	if p == nil || !policy.IncludeMethodDispatch {
		return make(map[string][]*basetypes.Edge, len(nodeIDs)), nil
	}
	projector, err := p.ensure(ctx)
	if err != nil {
		return nil, err
	}
	return projector.OutgoingContextBatch(ctx, nodeIDs, policy)
}

func (p *lazyMethodDispatchProjector) IncomingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	if p == nil || !policy.IncludeMethodDispatch {
		return make(map[string][]*basetypes.Edge, len(nodeIDs)), nil
	}
	projector, err := p.ensure(ctx)
	if err != nil {
		return nil, err
	}
	return projector.IncomingContextBatch(ctx, nodeIDs, policy)
}

func (p *lazyMethodDispatchProjector) InputCount() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.projector == nil {
		return 0
	}
	return p.projector.InputCount()
}

func (p *lazyMethodDispatchProjector) AnalysisRevision() analysiscontract.Revision {
	if p == nil {
		return analysiscontract.Revision{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.projector != nil {
		return p.projector.AnalysisRevision()
	}
	return p.revision
}

// AnalysisRevision returns the complete cache identity bound to this query
// engine and its projection inputs.
func (e *Engine) AnalysisRevision() analysiscontract.Revision {
	if e == nil {
		return analysiscontract.Revision{}
	}
	if e.view != nil {
		for _, projector := range e.view.projectors {
			if metadata, ok := projector.(projectionMetadata); ok {
				return metadata.AnalysisRevision()
			}
		}
	}
	return e.analysisRevision
}

// View returns the canonical evidence view used by this traversal engine.
func (e *Engine) View() *GraphView {
	if e == nil {
		return nil
	}
	return e.view
}

func newEngine(reader graph_store.ContextQueryReader, projectors ...ContextProjector) *Engine {
	revision := analysiscontract.Current(0)
	for _, projector := range projectors {
		if metadata, ok := projector.(projectionMetadata); ok {
			revision = metadata.AnalysisRevision()
		}
	}
	return &Engine{
		view:             newContextGraphView(reader, projectors...),
		analysisRevision: revision,
	}
}

func (e *Engine) currentProjectionInputs() int {
	if e == nil || e.view == nil {
		return 0
	}
	inputs := 0
	for _, projector := range e.view.projectors {
		if metadata, ok := projector.(projectionMetadata); ok {
			inputs += metadata.InputCount()
		}
	}
	return inputs
}

func (e *Engine) refreshProjectionRevision(ctx context.Context, policy Policy) error {
	if e == nil || e.view == nil {
		return nil
	}
	for _, projector := range e.view.projectors {
		if lazy, ok := projector.(*lazyMethodDispatchProjector); ok && lazy.Applies(policy) {
			return lazy.refresh(ctx)
		}
	}
	return nil
}
