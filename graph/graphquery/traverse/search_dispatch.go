package traverse

import (
	"context"
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type dispatchCallSiteKey struct {
	caller string
	file   string
	line   int
	column int
	site   string
}

type dispatchCallSiteProof struct {
	exactReceiver bool
}

// filterSupersededDispatchCalls removes interface calls superseded by an exact receiver call at the same source site.
func (recorder *pathRecorder) filterSupersededDispatchCalls(ctx context.Context, state pathState, edges []*basetypes.Edge, reverse bool) ([]*basetypes.Edge, error) {
	if recorder == nil || recorder.view == nil || recorder.policy.Profile != basetypes.FlowCall || !recorder.policy.IncludeMethodDispatch || len(edges) == 0 {
		return edges, nil
	}
	// GraphView appends query-only dispatch projections after persisted facts.
	if edges[0] != nil && edges[0].Kind == basetypes.EdgeMethodDispatchTo && (!reverse || !recorder.view.isDispatchDeclaration(state.node, recorder.policy)) {
		return edges, nil
	}
	if !reverse {
		if !recorder.hasInterfaceDispatchCall(edges) || !hasExactReceiverEvidenceIn(edges, recorder.policy.Confidence) {
			return edges, nil
		}
		return recorder.removeSupersededDispatchCalls(ctx, state, edges, false)
	}
	hasDispatchProjection, hasCallEdges := hasDispatchProjectionAndCalls(edges)
	declarationState := recorder.view.isDispatchDeclaration(state.node, recorder.policy)
	if !declarationState && !hasDispatchProjection {
		return edges, nil
	}
	if hasDispatchProjection && hasCallEdges && hasExactReceiverEvidenceIn(edges, recorder.policy.Confidence) {
		recorder.markSupersededDispatchDeclarations(edges)
	}
	if !declarationState {
		return edges, nil
	}
	return recorder.removeSupersededDispatchCalls(ctx, state, edges, true)
}

// hasInterfaceDispatchCall finds an abstract call target before checking receiver evidence.
func (recorder *pathRecorder) hasInterfaceDispatchCall(edges []*basetypes.Edge) bool {
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && recorder.view.isDispatchDeclaration(edge.To, recorder.policy) {
			return true
		}
	}
	return false
}

// hasDispatchProjectionAndCalls checks the edge kinds needed to suppress abstract roots.
func hasDispatchProjectionAndCalls(edges []*basetypes.Edge) (bool, bool) {
	hasProjection, hasCalls := false, false
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeMethodDispatchTo:
			hasProjection = true
		case basetypes.EdgeCalls:
			hasCalls = true
		}
		if hasProjection && hasCalls {
			return true, true
		}
	}
	return hasProjection, hasCalls
}

// hasExactReceiverEvidenceIn finds one typed receiver call accepted by the current confidence filter.
func hasExactReceiverEvidenceIn(edges []*basetypes.Edge, confidence ConfidenceFilter) bool {
	for _, edge := range edges {
		if hasExactReceiverEvidence(edge) && ConfidenceAllows(edge, confidence) {
			return true
		}
	}
	return false
}

// markSupersededDispatchDeclarations records interface methods already reached through an exact concrete call.
func (recorder *pathRecorder) markSupersededDispatchDeclarations(edges []*basetypes.Edge) {
	for _, call := range edges {
		if !hasExactReceiverEvidence(call) || !ConfidenceAllows(call, recorder.policy.Confidence) {
			continue
		}
		for _, projection := range edges {
			if projection == nil || projection.Kind != basetypes.EdgeMethodDispatchTo || projection.To != call.To ||
				!recorder.view.isDispatchDeclaration(projection.From, recorder.policy) {
				continue
			}
			if recorder.suppressedDispatchNodes == nil {
				recorder.suppressedDispatchNodes = make(map[string]struct{})
			}
			recorder.suppressedDispatchNodes[projection.From] = struct{}{}
		}
	}
}

// removeSupersededDispatchCalls prunes abstract same-site calls while preserving other interface callers.
func (recorder *pathRecorder) removeSupersededDispatchCalls(ctx context.Context, state pathState, edges []*basetypes.Edge, reverse bool) ([]*basetypes.Edge, error) {
	var filtered []*basetypes.Edge
	for index, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls ||
			(reverse && edge.To != state.node) || (!reverse && !recorder.view.isDispatchDeclaration(edge.To, recorder.policy)) {
			if filtered != nil {
				filtered = append(filtered, edge)
			}
			continue
		}
		exact, err := recorder.hasExactReceiverCallAtSite(ctx, edge, edges)
		if err != nil {
			return nil, err
		}
		if exact {
			if recorder.suppressedDispatchNodes == nil {
				recorder.suppressedDispatchNodes = make(map[string]struct{})
			}
			recorder.suppressedDispatchNodes[edge.To] = struct{}{}
			if filtered == nil {
				filtered = make([]*basetypes.Edge, 0, len(edges)-1)
				filtered = append(filtered, edges[:index]...)
			}
			continue
		}
		if filtered != nil {
			filtered = append(filtered, edge)
		}
	}
	if filtered == nil {
		return edges, nil
	}
	return filtered, nil
}

// hasExactReceiverCallAtSite checks one callsite once per query and reuses same-frontier evidence first.
func (recorder *pathRecorder) hasExactReceiverCallAtSite(ctx context.Context, call *basetypes.Edge, observed []*basetypes.Edge) (bool, error) {
	key, ok := dispatchCallSiteKeyOf(call)
	if !ok {
		return false, nil
	}
	if proof, exists := recorder.dispatchCallSiteProofs[key]; exists {
		return proof.exactReceiver, nil
	}
	for _, candidate := range observed {
		if exactReceiverCallAtSameSite(call, candidate, recorder.policy.Confidence) {
			recorder.rememberDispatchCallSite(key, true)
			return true, nil
		}
	}
	if recorder.view.contextReader == nil || call.From == "" {
		recorder.rememberDispatchCallSite(key, false)
		return false, nil
	}
	siblings, err := graph_store.ReadOutEdgesStrict(ctx, recorder.view.contextReader, call.From)
	if err != nil {
		return false, err
	}
	recordQueryWork(ctx, len(siblings), 0, 0)
	for _, candidate := range siblings {
		if exactReceiverCallAtSameSite(call, candidate, recorder.policy.Confidence) {
			recorder.rememberDispatchCallSite(key, true)
			return true, nil
		}
	}
	recorder.rememberDispatchCallSite(key, false)
	return false, nil
}

// rememberDispatchCallSite retains an exact-receiver lookup for this query.
func (recorder *pathRecorder) rememberDispatchCallSite(key dispatchCallSiteKey, exact bool) {
	if recorder.dispatchCallSiteProofs == nil {
		recorder.dispatchCallSiteProofs = make(map[dispatchCallSiteKey]dispatchCallSiteProof)
	}
	recorder.dispatchCallSiteProofs[key] = dispatchCallSiteProof{exactReceiver: exact}
}

// exactReceiverCallAtSameSite reports whether a typed concrete call shares the interface callsite.
func exactReceiverCallAtSameSite(call, candidate *basetypes.Edge, confidence ConfidenceFilter) bool {
	if call == nil || candidate == nil || candidate.Kind != basetypes.EdgeCalls || call.From != candidate.From || call.To == candidate.To ||
		!hasExactReceiverEvidence(candidate) || !ConfidenceAllows(candidate, confidence) {
		return false
	}
	return sameDispatchCallSite(call, candidate)
}

// hasExactReceiverEvidence requires a stable, typed receiver resolution.
func hasExactReceiverEvidence(edge *basetypes.Edge) bool {
	return edge != nil && edge.Kind == basetypes.EdgeCalls && edge.Origin == basetypes.OriginASTResolved && edge.Meta != nil &&
		edge.Meta[basetypes.MetaResolverReason] == basetypes.ResolverReasonTypedReceiver &&
		edge.Meta[basetypes.MetaReceiverEvidence] == basetypes.ReceiverEvidenceTyped &&
		edge.Meta[basetypes.MetaReceiverMayVary] != true && len(basetypes.CallReceiverValues(edge.Meta)) == 1
}

// sameDispatchCallSite compares stable IDs or exact source coordinates.
func sameDispatchCallSite(left, right *basetypes.Edge) bool {
	leftSite, rightSite := callSiteIdentity(left), callSiteIdentity(right)
	if leftSite != "" && rightSite != "" {
		return leftSite == rightSite
	}
	return left.SourceFile != "" && normalizeDispatchSourcePath(left.SourceFile) == normalizeDispatchSourcePath(right.SourceFile) &&
		left.Line > 0 && left.Line == right.Line && left.SourceCol > 0 && left.SourceCol == right.SourceCol
}

// dispatchCallSiteKeyOf builds the per-query cache key for one interface call.
func dispatchCallSiteKeyOf(edge *basetypes.Edge) (dispatchCallSiteKey, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.From == "" {
		return dispatchCallSiteKey{}, false
	}
	key := dispatchCallSiteKey{caller: edge.From, file: normalizeDispatchSourcePath(edge.SourceFile), line: edge.Line, column: edge.SourceCol, site: callSiteIdentity(edge)}
	return key, key.site != "" || key.file != "" && key.line > 0 && key.column > 0
}

// callSiteIdentity returns the parser-bound invocation identity when present.
func callSiteIdentity(edge *basetypes.Edge) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	site, _ := edge.Meta[basetypes.MetaCallSiteID].(string)
	return site
}

// normalizeDispatchSourcePath normalizes slash direction before location comparison.
func normalizeDispatchSourcePath(file string) string {
	if file == "" {
		return ""
	}
	return path.Clean(strings.ReplaceAll(file, `\`, "/"))
}
