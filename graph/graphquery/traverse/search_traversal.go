package traverse

import (
	"context"
	"sort"
	"strconv"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func (e *Engine) forward(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	return selectReturnedPaths(e.enumerateForward(ctx, starts, targets, policy), policy)
}

func (e *Engine) reverse(ctx context.Context, sinks, sources []string, policy Policy) QueryResult {
	return selectReturnedPaths(e.enumerateReverse(ctx, sinks, sources, policy), policy)
}

func (e *Engine) bidirectional(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	if len(starts) == 0 || len(targets) == 0 {
		return QueryResult{}
	}
	return selectReturnedPaths(e.enumerateBetween(ctx, starts, targets, policy), policy)
}

func selectReturnedPaths(result QueryResult, policy Policy) QueryResult {
	if policy.ReturnMode == querypolicy.ReturnTopPaths || len(result.Paths) < 2 {
		return result
	}
	selected := make(map[string]Path)
	for _, path := range result.Paths {
		key := endpointPairKey(path)
		current, exists := selected[key]
		if !exists || betterQueryPath(path, current, policy.ReturnMode) {
			selected[key] = path
		}
	}
	result.Paths = result.Paths[:0]
	result.Reachable = result.Reachable[:0]
	for _, path := range selected {
		result.Paths = append(result.Paths, path)
	}
	sort.SliceStable(result.Paths, func(i, j int) bool {
		return pathKey(result.Paths[i]) < pathKey(result.Paths[j])
	})
	for _, path := range result.Paths {
		if len(path.Nodes) > 0 {
			result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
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

func betterQueryPath(candidate, current Path, mode ReturnMode) bool {
	if mode == querypolicy.ReturnShortestPair {
		if len(candidate.Edges) != len(current.Edges) {
			return len(candidate.Edges) < len(current.Edges)
		}
		return pathKey(candidate) < pathKey(current)
	}
	return betterPath(candidate, current)
}

func recordRootGap(codes map[string]map[string]struct{}, root, code string) {
	if code == "" {
		return
	}
	if codes[root] == nil {
		codes[root] = make(map[string]struct{})
	}
	codes[root][code] = struct{}{}
}

func appendBindingConflictGaps(result *QueryResult, roots []string, targets map[string]struct{}, codes map[string]map[string]struct{}) {
	targetIDs := make([]string, 0, len(targets))
	for target := range targets {
		targetIDs = append(targetIDs, target)
	}
	sort.Strings(targetIDs)
	for _, root := range roots {
		rootCodes := make([]string, 0, len(codes[root]))
		for code := range codes[root] {
			rootCodes = append(rootCodes, code)
		}
		sort.Strings(rootCodes)
		for _, code := range rootCodes {
			if len(targetIDs) == 0 {
				result.Gaps = appendQueryGap(result.Gaps, QueryGap{Code: code, From: root})
				continue
			}
			for _, target := range targetIDs {
				if resultHasPairPath(result.Paths, root, target) {
					continue
				}
				kind := basetypes.EdgeReturnsTo
				if code == gapMemoryBindingMissing || code == gapFieldBindingMissing || code == gapContainerBindingMissing {
					kind = ""
				} else if code == gapSlotConflict {
					kind = basetypes.EdgeArgOf
				}
				result.Gaps = appendQueryGap(result.Gaps, QueryGap{Code: code, From: root, To: target, Kind: kind})
			}
		}
	}
}

// resultHasPairPath checks whether this exact endpoint pair has a returned path.
func resultHasPairPath(paths []Path, root, target string) bool {
	for _, path := range paths {
		if len(path.Nodes) > 0 && path.Nodes[0] == root && path.Nodes[len(path.Nodes)-1] == target {
			return true
		}
	}
	return false
}

func nextPathStates(state pathState, edges []*basetypes.Edge, reverse bool, policy Policy) []pathState {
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
				if source.valid() && len(callFrames) > 0 && callFrames[len(callFrames)-1].matchesCallContext(edge, fact) {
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
		seen := cloneStringSet(state.seen)
		seen[identity] = struct{}{}
		result = append(result, pathState{
			node: next, root: state.root, path: extendPath(state.path, edge, next), seen: seen, depth: state.depth + 1,
			source: source, callFrames: callFrames, framework: framework,
		})
	}
	return result
}

func taintStateIdentity(node string, frames []taintCallFrame, framework basetypes.FrameworkBinding) string {
	identity := node
	if framework.Valid() {
		identity += "\x00framework:" + framework.DispatchID + "\x00entry:" + framework.RuntimeEntryID
	}
	for _, frame := range frames {
		identity += "\x00" + frame.Caller + "\x00" + frame.Callee + "\x00" + frame.CallSiteID + "\x00" + frame.OccurrenceID
		if frame.HasArgumentSlot {
			identity += "\x00arg:" + strconv.Itoa(frame.ArgumentSlot)
		}
		for _, slot := range frame.ReturnSlots {
			identity += "\x00ret:" + strconv.Itoa(slot)
		}
	}
	return identity
}
