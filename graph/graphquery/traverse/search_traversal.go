package traverse

import (
	"context"
	"sort"
	"strconv"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func (e *Engine) forward(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	return selectReturnedPathsCached(e.enumerateForward(ctx, starts, targets, policy), policy, identityCache(ctx))
}

func (e *Engine) reverse(ctx context.Context, sinks, sources []string, policy Policy) QueryResult {
	return selectReturnedPathsCached(e.enumerateReverse(ctx, sinks, sources, policy), policy, identityCache(ctx))
}

func (e *Engine) bidirectional(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	if len(starts) == 0 || len(targets) == 0 {
		return QueryResult{}
	}
	return selectReturnedPathsCached(e.enumerateBetween(ctx, starts, targets, policy), policy, identityCache(ctx))
}

func selectReturnedPaths(result QueryResult, policy Policy) QueryResult {
	return selectReturnedPathsCached(result, policy, newEdgeIdentityCache())
}

// selectReturnedPathsCached applies explicit pair selection using query-local identities.
func selectReturnedPathsCached(result QueryResult, policy Policy, cache *edgeIdentityCache) QueryResult {
	if policy.Profile == basetypes.FlowTaint {
		for i := range result.Paths {
			result.Paths[i].ValueProof = graphquery.ValueProofOf(result.Paths[i])
		}
	}
	if policy.ReturnMode == querypolicy.ReturnTopPaths || len(result.Paths) < 2 {
		return result
	}
	ranked, err := cache.rankPaths(result.Paths)
	if err != nil {
		result.Error = err
		return result
	}
	selected := make(map[string]rankedPath)
	for _, path := range ranked {
		key := endpointPairKey(path.path)
		current, exists := selected[key]
		if !exists || betterRankedPath(path, current, policy.ReturnMode) {
			selected[key] = path
		}
	}
	ranked = ranked[:0]
	result.Reachable = result.Reachable[:0]
	for _, path := range selected {
		ranked = append(ranked, path)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].key < ranked[j].key
	})
	result.Paths = make([]Path, len(ranked))
	for index, path := range ranked {
		result.Paths[index] = path.path
		if len(path.path.Nodes) > 0 {
			result.Reachable = append(result.Reachable, path.path.Nodes[len(path.path.Nodes)-1])
		}
	}
	return result
}

func endpointPairKey(path Path) string {
	if len(path.Nodes) == 0 {
		return ""
	}
	return path.Nodes[0] + "\x00" + path.Nodes[len(path.Nodes)-1]
}

func nextPathStates(state pathState, edges []*basetypes.Edge, reverse bool, policy Policy, queryResult *QueryResult) []pathState {
	result := make([]pathState, 0, len(edges))
	for _, edge := range edges {
		if !taintTransitionAllowed(state, edge, reverse, policy) {
			continue
		}
		next := edge.To
		if reverse {
			next = edge.From
		}
		source := state.source
		framework := state.framework
		callFrames := append([]taintCallFrame(nil), state.callFrames...)
		if edge.Kind == basetypes.EdgeRouteToHandler {
			if binding, ok := basetypes.FrameworkBindingFromMeta(edge.Meta); ok && binding.Valid() {
				framework = binding
			}
		}
		if binding, ok := sourceBindingForState(state, edge, policy); ok {
			source = binding
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		callFrames = transitionCaptureFrames(callFrames, edge, reverse, state.node, policy)
		if !reverse && len(callFrames) > 0 && edge.Kind == basetypes.EdgeValueFlow && fact.HasReturnIndex && edge.To == callFrames[len(callFrames)-1].Callee {
			callFrames[len(callFrames)-1].ReturnSlots = []int{fact.ReturnIndex}
		}
		if reverse {
			switch edge.Kind {
			case basetypes.EdgeReturnsTo:
				if frame, ok := reverseCallFrameFromReturn(edge, fact); ok {
					callFrames = append(callFrames, frame)
				}
			case basetypes.EdgeArgOf:
				if len(callFrames) > 0 && callFrames[len(callFrames)-1].matchesArgument(edge, fact) {
					callFrames = callFrames[:len(callFrames)-1]
				}
			case basetypes.EdgeCalls:
				if len(callFrames) > 0 && callFrames[len(callFrames)-1].matchesCallContext(edge, fact) {
					callFrames = callFrames[:len(callFrames)-1]
				}
			}
		} else {
			switch edge.Kind {
			case basetypes.EdgeCalls, basetypes.EdgeArgOf:
				if frame, ok := callFrameFromEdge(state.node, edge, fact, policy); ok {
					callFrames = append(callFrames, frame)
				}
			case basetypes.EdgeReturnsTo:
				if len(callFrames) > 0 && callFrames[len(callFrames)-1].matchesReturn(edge, fact) {
					callFrames = callFrames[:len(callFrames)-1]
				}
			}
		}
		identity := taintStateIdentity(next, callFrames, framework)
		if _, exists := state.seen[identity]; exists {
			continue
		}
		if exceedsNodeOccurrenceBudget(state.path.Nodes, next, policy.Budget.MaxNodeOccurrences) {
			recordQueryBound(queryResult, graphquery.TruncationMaxNodeOccurrences, 0)
			continue
		}
		seen := cloneStringSet(state.seen)
		seen[identity] = struct{}{}
		stopReason := ""
		if reverse && policy.PreferBoundaryPaths && nameOnlyCandidateBoundary(edge) {
			stopReason = analysiscontract.GapCandidateIdentityUnproven
		}
		result = append(result, pathState{
			stopReason: stopReason,
			node:       next, root: state.root, path: extendPath(state.path, edge, next), seen: seen, depth: state.depth + 1,
			source: source, callFrames: callFrames, framework: framework,
		})
	}
	return result
}

// exceedsNodeOccurrenceBudget counts exact IDs without allocating another per-branch map.
func exceedsNodeOccurrenceBudget(nodes []string, next string, limit int) bool {
	if limit <= 0 {
		limit = querypolicy.DefaultMaxNodeOccurrences
	}
	count := 0
	for index := len(nodes) - 1; index >= 0; index-- {
		if nodes[index] == next {
			count++
			if count >= limit {
				return true
			}
		}
	}
	return false
}

const independentReturnIdentity = "\x00independent-return"

func taintStateIdentity(node string, frames []taintCallFrame, framework basetypes.FrameworkBinding) string {
	identity := node
	if framework.Valid() {
		identity += "\x00framework:" + framework.DispatchID + "\x00entry:" + framework.RuntimeEntryID
	}
	for _, frame := range frames {
		identity += "\x00" + frame.Caller + "\x00" + frame.Callee + "\x00" + frame.CallSiteID + "\x00" + frame.OccurrenceID
		if frame.IndependentReturn {
			identity += independentReturnIdentity
		}
		if frame.Creator.Valid() {
			identity += "\x00" + frame.Creator.Caller + "\x00" + frame.Creator.Callee + "\x00" + frame.Creator.CallSite + "\x00" + frame.Creator.Occurrence
		}
		if frame.HasArgumentSlot {
			identity += "\x00arg:" + strconv.Itoa(frame.ArgumentSlot)
		}
		for _, slot := range frame.ReturnSlots {
			identity += "\x00ret:" + strconv.Itoa(slot)
		}
	}
	return identity
}
