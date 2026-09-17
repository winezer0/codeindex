package traverse

import (
	"context"
	"sort"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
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
