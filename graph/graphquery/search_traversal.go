package graphquery

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

type traversalState struct {
	node  string
	path  Path
	depth int
}

func normalizePolicy(policy Policy) Policy {
	if len(policy.AllowedKinds) == 0 && len(policy.AllowedFamilies) == 0 && policy.Profile != "" {
		policy.AllowedKinds = basetypes.FlowKinds(policy.Profile)
	}
	if policy.Profile == basetypes.FlowCall || policy.Profile == basetypes.FlowTaint {
		policy.IncludeRouteHandlers = true
		policy.IncludeMethodDispatch = true
	}
	if policy.Profile == basetypes.FlowTaint {
		// Taint paths may use call, dispatch, and route edges as execution
		// context, but must contain a real data-flow hop before they are
		// reported as taint evidence.
		policy.ReturnMode = ReturnTopPaths
	}
	if policy.Budget.MaxDepth <= 0 {
		policy.Budget.MaxDepth = 32
	}
	if policy.Budget.MaxPaths <= 0 {
		policy.Budget.MaxPaths = 100
	}
	if policy.Budget.MaxFanout <= 0 {
		policy.Budget.MaxFanout = 100
	}
	if policy.Budget.MaxStates <= 0 {
		policy.Budget.MaxStates = 10000
	}
	if policy.Budget.MaxCandidates <= 0 {
		policy.Budget.MaxCandidates = 8
	}
	if policy.ReturnMode == "" {
		policy.ReturnMode = ReturnBestPairs
	}
	if policy.ReturnMode != ReturnBestPairs && policy.ReturnMode != ReturnShortestPair && policy.ReturnMode != ReturnTopPaths {
		policy.ReturnMode = ReturnBestPairs
	}
	if len(policy.SeedRelations) == 0 {
		policy.SeedRelations = []basetypes.EdgeKind{basetypes.EdgeCalls}
	}
	policy.Budget = Budget{MaxDepth: policy.Budget.MaxDepth, MaxPaths: policy.Budget.MaxPaths, MaxFanout: policy.Budget.MaxFanout, MaxStates: policy.Budget.MaxStates, MaxCandidates: policy.Budget.MaxCandidates}
	return policy
}
func (e *QueryEngine) forward(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	if policy.ReturnMode == ReturnTopPaths {
		return e.enumerateForward(ctx, starts, targets, policy)
	}
	result := QueryResult{}
	for _, start := range uniqueStrings(starts) {
		if len(result.Paths) >= policy.Budget.MaxPaths {
			result.Truncated = true
			break
		}
		partPolicy := policy
		partPolicy.Budget.MaxPaths = policy.Budget.MaxPaths - len(result.Paths)
		partPolicy.Budget.MaxStates = policy.Budget.MaxStates - result.Visited
		if partPolicy.Budget.MaxStates <= 0 {
			result.Truncated = true
			break
		}
		part := e.forwardRoot(ctx, start, targets, partPolicy)
		result = mergePathResults(result, part, policy)
	}
	return result
}
func (e *QueryEngine) forwardRoot(ctx context.Context, start string, targets []string, policy Policy) QueryResult {
	targetSet := stringSet(targets)
	queue := initialStates([]string{start})
	visited := make(map[string]struct{}, len(queue))
	result := QueryResult{}
	for len(queue) > 0 && len(result.Paths) < policy.Budget.MaxPaths && result.Visited < policy.Budget.MaxStates {
		if cancelled(ctx) {
			result.Truncated = true
			break
		}
		state := queue[0]
		queue = queue[1:]
		if _, seen := visited[state.node]; seen {
			continue
		}
		visited[state.node] = struct{}{}
		result.Visited++
		if state.depth >= policy.Budget.MaxDepth {
			result.Truncated = true
			if shouldRecord(state, targetSet, []string{start}) {
				result.Paths = append(result.Paths, state.path)
				result.Reachable = append(result.Reachable, state.node)
			}
			continue
		}
		edges, err := e.view.OutgoingContext(ctx, state.node, policy)
		if err != nil {
			result.Error = err
			return result
		}
		observeEdges(&result, edges)
		if len(edges) > policy.Budget.MaxFanout {
			edges = edges[:policy.Budget.MaxFanout]
			result.Truncated = true
		}
		if len(targetSet) > 0 && shouldRecord(state, targetSet, []string{start}) {
			result.Paths = append(result.Paths, state.path)
			result.Reachable = append(result.Reachable, state.node)
			continue
		}
		if len(targetSet) == 0 && len(edges) == 0 && shouldRecord(state, targetSet, []string{start}) {
			result.Paths = append(result.Paths, state.path)
			result.Reachable = append(result.Reachable, state.node)
		}
		for _, edge := range edges {
			queue = append(queue, traversalState{
				node:  edge.To,
				path:  extendPath(state.path, edge, edge.To),
				depth: state.depth + 1,
			})
		}
	}
	if len(queue) > 0 {
		result.Truncated = true
	}
	return result
}
func (e *QueryEngine) reverse(ctx context.Context, sinks, sources []string, policy Policy) QueryResult {
	if policy.ReturnMode == ReturnTopPaths {
		return e.enumerateReverse(ctx, sinks, sources, policy)
	}
	result := QueryResult{}
	for _, sink := range uniqueStrings(sinks) {
		if len(result.Paths) >= policy.Budget.MaxPaths {
			result.Truncated = true
			break
		}
		partPolicy := policy
		partPolicy.Budget.MaxPaths = policy.Budget.MaxPaths - len(result.Paths)
		partPolicy.Budget.MaxStates = policy.Budget.MaxStates - result.Visited
		if partPolicy.Budget.MaxStates <= 0 {
			result.Truncated = true
			break
		}
		part := e.reverseRoot(ctx, sink, sources, partPolicy)
		result = mergePathResults(result, part, policy)
	}
	return result
}
func (e *QueryEngine) reverseRoot(ctx context.Context, sink string, sources []string, policy Policy) QueryResult {
	targetSet := stringSet(sources)
	queue := initialStates([]string{sink})
	visited := make(map[string]struct{}, len(queue))
	result := QueryResult{}
	for len(queue) > 0 && len(result.Paths) < policy.Budget.MaxPaths && result.Visited < policy.Budget.MaxStates {
		if cancelled(ctx) {
			result.Truncated = true
			break
		}
		state := queue[0]
		queue = queue[1:]
		if _, seen := visited[state.node]; seen {
			continue
		}
		visited[state.node] = struct{}{}
		result.Visited++
		if state.depth >= policy.Budget.MaxDepth {
			result.Truncated = true
			if shouldRecord(state, targetSet, []string{sink}) {
				path := reversePath(state.path)
				result.Paths = append(result.Paths, path)
				result.Reachable = append(result.Reachable, state.node)
			}
			continue
		}
		edges, err := e.view.IncomingContext(ctx, state.node, policy)
		if err != nil {
			result.Error = err
			return result
		}
		observeEdges(&result, edges)
		if len(edges) > policy.Budget.MaxFanout {
			edges = edges[:policy.Budget.MaxFanout]
			result.Truncated = true
		}
		if len(targetSet) > 0 && shouldRecord(state, targetSet, []string{sink}) {
			result.Paths = append(result.Paths, reversePath(state.path))
			result.Reachable = append(result.Reachable, state.node)
			continue
		}
		if len(targetSet) == 0 && len(edges) == 0 && shouldRecord(state, targetSet, []string{sink}) {
			result.Paths = append(result.Paths, reversePath(state.path))
			result.Reachable = append(result.Reachable, state.node)
		}
		for _, edge := range edges {
			queue = append(queue, traversalState{
				node:  edge.From,
				path:  extendPath(state.path, edge, edge.From),
				depth: state.depth + 1,
			})
		}
	}
	if len(queue) > 0 {
		result.Truncated = true
	}
	return result
}
func (e *QueryEngine) bidirectional(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	if len(starts) == 0 || len(targets) == 0 {
		return QueryResult{}
	}
	if policy.ReturnMode == ReturnTopPaths {
		return e.enumerateBetween(ctx, starts, targets, policy)
	}
	result := QueryResult{}
	seen := make(map[string]struct{})
	for _, start := range uniqueStrings(starts) {
		for _, target := range uniqueStrings(targets) {
			if len(result.Paths) >= policy.Budget.MaxPaths {
				result.Truncated = true
				return result
			}
			pair := e.bidirectionalPair(ctx, start, target, policy)
			if pair.Error != nil {
				result.Error = pair.Error
				return result
			}
			result.Visited += pair.Visited
			result.Stats = mergeQueryStats(result.Stats, pair.Stats)
			result.Truncated = result.Truncated || pair.Truncated
			for _, path := range pair.Paths {
				key := pathKey(path)
				if _, exists := seen[key]; exists {
					continue
				}
				seen[key] = struct{}{}
				result.Paths = append(result.Paths, path)
				result.Reachable = append(result.Reachable, target)
			}
		}
	}
	return result
}
func (e *QueryEngine) bidirectionalPair(ctx context.Context, start, target string, policy Policy) QueryResult {
	left := e.forwardMap(ctx, []string{start}, policy)
	right := e.reverseMap(ctx, []string{target}, policy)
	result := QueryResult{Visited: left.visited + right.visited, Truncation: Truncation{Truncated: left.truncated || right.truncated}}
	if left.err != nil {
		result.Error = left.err
		return result
	}
	if right.err != nil {
		result.Error = right.err
		return result
	}
	result.Stats = mergeQueryStats(left.stats, right.stats)
	var best *Path
	for meet, leftPath := range left.paths {
		rightPath, ok := right.paths[meet]
		if !ok {
			continue
		}
		path := combinePaths(leftPath, rightPath)
		if len(path.Edges) > policy.Budget.MaxDepth {
			result.Truncated = true
			continue
		}
		if best == nil || betterQueryPath(path, *best, policy.ReturnMode) {
			candidate := path
			best = &candidate
		}
	}
	if best != nil {
		result.Paths = append(result.Paths, *best)
	}
	return result
}
func betterQueryPath(candidate, current Path, mode ReturnMode) bool {
	if mode == ReturnShortestPair {
		if len(candidate.Edges) != len(current.Edges) {
			return len(candidate.Edges) < len(current.Edges)
		}
		return pathKey(candidate) < pathKey(current)
	}
	return betterPath(candidate, current)
}

type traversalMap struct {
	paths     map[string]Path
	visited   int
	truncated bool
	stats     QueryStats
	err       error
}

func (e *QueryEngine) forwardMap(ctx context.Context, starts []string, policy Policy) traversalMap {
	return e.buildMap(ctx, starts, policy, false)
}
func (e *QueryEngine) reverseMap(ctx context.Context, targets []string, policy Policy) traversalMap {
	return e.buildMap(ctx, targets, policy, true)
}
func (e *QueryEngine) buildMap(ctx context.Context, roots []string, policy Policy, reverse bool) traversalMap {
	result := traversalMap{paths: make(map[string]Path)}
	queue := initialStates(roots)
	for len(queue) > 0 && result.visited < policy.Budget.MaxStates {
		if cancelled(ctx) {
			result.truncated = true
			break
		}
		state := queue[0]
		queue = queue[1:]
		if _, exists := result.paths[state.node]; exists {
			continue
		}
		result.paths[state.node] = state.path
		result.visited++
		if state.depth >= policy.Budget.MaxDepth {
			result.truncated = true
			continue
		}
		var edges []*basetypes.Edge
		var err error
		if reverse {
			edges, err = e.view.IncomingContext(ctx, state.node, policy)
		} else {
			edges, err = e.view.OutgoingContext(ctx, state.node, policy)
		}
		if err != nil {
			result.err = err
			return result
		}
		observeStats(&result.stats, edges)
		if len(edges) > policy.Budget.MaxFanout {
			edges = edges[:policy.Budget.MaxFanout]
			result.truncated = true
		}
		for _, edge := range edges {
			node := edge.To
			if reverse {
				node = edge.From
			}
			queue = append(queue, traversalState{node: node, path: extendPath(state.path, edge, node), depth: state.depth + 1})
		}
	}
	if len(queue) > 0 {
		result.truncated = true
	}
	return result
}
