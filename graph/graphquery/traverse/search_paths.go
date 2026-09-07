package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

type pathState struct {
	node  string
	path  Path
	seen  map[string]struct{}
	depth int
}

// enumerateForward returns multiple source-to-target or source-to-leaf paths.
func (e *Engine) enumerateForward(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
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
		part := e.enumerateRoot(ctx, start, stringSet(targets), false, partPolicy)
		result = mergePathResults(result, part, policy)
	}
	return result
}

// enumerateReverse returns multiple source-to-sink paths while starting from sinks.
func (e *Engine) enumerateReverse(ctx context.Context, sinks, sources []string, policy Policy) QueryResult {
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
		part := e.enumerateRoot(ctx, sink, stringSet(sources), true, partPolicy)
		result = mergePathResults(result, part, policy)
	}
	return result
}

// enumerateBetween returns multiple paths for every requested source/sink pair.
func (e *Engine) enumerateBetween(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	result := QueryResult{}
	targetSet := stringSet(targets)
	for _, start := range uniqueStrings(starts) {
		if len(result.Paths) >= policy.Budget.MaxPaths {
			result.Truncated = true
			return result
		}
		partPolicy := policy
		partPolicy.Budget.MaxPaths = policy.Budget.MaxPaths - len(result.Paths)
		partPolicy.Budget.MaxStates = policy.Budget.MaxStates - result.Visited
		if partPolicy.Budget.MaxStates <= 0 {
			result.Truncated = true
			return result
		}
		part := e.enumerateRoot(ctx, start, targetSet, false, partPolicy)
		result = mergePathResults(result, part, policy)
	}
	return result
}
func (e *Engine) enumerateRoot(ctx context.Context, root string, targets map[string]struct{}, reverse bool, policy Policy) QueryResult {
	result := QueryResult{}
	if root == "" {
		return result
	}
	queue := []pathState{{node: root, path: Path{Nodes: []string{root}}, seen: map[string]struct{}{root: {}}}}
	for len(queue) > 0 && result.Visited < policy.Budget.MaxStates {
		if cancelled(ctx) {
			result.Truncated = true
			break
		}
		state := queue[0]
		queue = queue[1:]
		result.Visited++
		edges, err := e.traversalEdges(ctx, state.node, reverse, policy)
		if err != nil {
			result.Error = err
			return result
		}
		remainingEdges := policy.Budget.MaxEdges - result.Stats.TraversedEdges
		if remainingEdges <= 0 {
			result.Truncated = true
			break
		}
		if len(edges) > remainingEdges {
			edges = edges[:remainingEdges]
			result.Truncated = true
		}
		observeEdges(&result, edges)
		if state.depth >= policy.Budget.MaxDepth {
			result.Truncated = true
			e.recordEnumeratedPath(&result, state, targets, len(edges) == 0, reverse, policy)
			continue
		}
		if len(edges) > policy.Budget.MaxFanout {
			edges = edges[:policy.Budget.MaxFanout]
			result.Truncated = true
		}
		if e.recordEnumeratedPath(&result, state, targets, len(edges) == 0, reverse, policy) {
			continue
		}
		for _, edge := range edges {
			next := edge.To
			if reverse {
				next = edge.From
			}
			if _, exists := state.seen[next]; exists {
				continue
			}
			seen := cloneStringSet(state.seen)
			seen[next] = struct{}{}
			queue = append(queue, pathState{
				node: next, path: extendPath(state.path, edge, next), seen: seen, depth: state.depth + 1,
			})
		}
	}
	if len(queue) > 0 {
		result.Truncated = true
	}
	return result
}
func (e *Engine) traversalEdges(ctx context.Context, nodeID string, reverse bool, policy Policy) ([]*basetypes.Edge, error) {
	if reverse {
		return e.view.IncomingContext(ctx, nodeID, policy)
	}
	return e.view.OutgoingContext(ctx, nodeID, policy)
}
func (e *Engine) recordEnumeratedPath(result *QueryResult, state pathState, targets map[string]struct{}, leaf, reverse bool, policy Policy) bool {
	if len(targets) > 0 {
		if state.depth == 0 {
			return false
		}
		if _, ok := targets[state.node]; !ok {
			if leaf && pathEndsAtUnresolved(state.path) {
				result.BoundaryPaths = append(result.BoundaryPaths, state.path)
			}
			return false
		}
		if policy.Profile == basetypes.FlowTaint && !pathHasDataFlow(state.path) {
			return false
		}
		path := state.path
		if reverse {
			path = reversePath(path)
		}
		result.Paths = append(result.Paths, path)
		result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
		return len(targets) == 1
	}
	if state.depth == 0 || !leaf {
		return false
	}
	if policy.Profile == basetypes.FlowTaint && !pathHasDataFlow(state.path) {
		return false
	}
	path := state.path
	if reverse {
		path = reversePath(path)
	}
	result.Paths = append(result.Paths, path)
	result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
	return false
}

func pathEndsAtUnresolved(path Path) bool {
	if len(path.Edges) == 0 {
		return false
	}
	edge := path.Edges[len(path.Edges)-1]
	return edge != nil && basetypes.IsUnresolvedTarget(edge.To)
}
func pathHasDataFlow(path Path) bool {
	for _, edge := range path.Edges {
		if edge != nil && basetypes.IsDataFlowKind(edge.Kind) {
			return true
		}
	}
	return false
}
func mergePathResults(result, part QueryResult, policy Policy) QueryResult {
	result.Visited += part.Visited
	result.Stats = mergeQueryStats(result.Stats, part.Stats)
	result.BoundaryPaths = append(result.BoundaryPaths, part.BoundaryPaths...)
	result.Truncated = result.Truncated || part.Truncated
	if result.Error == nil {
		result.Error = part.Error
	}
	seen := make(map[string]struct{}, len(result.Paths)+len(part.Paths))
	for _, path := range result.Paths {
		seen[pathKey(path)] = struct{}{}
	}
	for _, path := range part.Paths {
		if len(result.Paths) >= policy.Budget.MaxPaths {
			result.Truncated = true
			break
		}
		key := pathKey(path)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result.Paths = append(result.Paths, path)
		result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
	}
	sort.SliceStable(result.Paths, func(i, j int) bool {
		return betterPath(result.Paths[i], result.Paths[j])
	})
	return result
}
func cloneStringSet(values map[string]struct{}) map[string]struct{} {
	clone := make(map[string]struct{}, len(values)+1)
	for value := range values {
		clone[value] = struct{}{}
	}
	return clone
}
