package graphquery

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

func stringSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value != "" {
			set[value] = struct{}{}
		}
	}
	return set
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func cancelled(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

func initialStates(nodes []string) []traversalState {
	states := make([]traversalState, 0, len(nodes))
	seen := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		if node == "" {
			continue
		}
		if _, exists := seen[node]; exists {
			continue
		}
		seen[node] = struct{}{}
		states = append(states, traversalState{node: node, path: Path{Nodes: []string{node}}})
	}
	return states
}

func shouldRecord(state traversalState, targets map[string]struct{}, roots []string) bool {
	if len(targets) > 0 {
		_, ok := targets[state.node]
		return ok && state.depth > 0
	}
	return state.depth > 0 && !containsString(roots, state.node)
}

func betterPath(candidate, current Path) bool {
	if len(candidate.Edges) != len(current.Edges) {
		return len(candidate.Edges) < len(current.Edges)
	}
	candidateConfidence := pathConfidence(candidate)
	currentConfidence := pathConfidence(current)
	if candidateConfidence != currentConfidence {
		return candidateConfidence > currentConfidence
	}
	return pathKey(candidate) < pathKey(current)
}

func pathConfidence(path Path) float64 {
	if len(path.Edges) == 0 {
		return 1
	}
	confidence := 1.0
	for _, edge := range path.Edges {
		if edge == nil {
			return 0
		}
		score := edge.Confidence
		if score == 0 {
			score = basetypes.EdgeTierScore(edge.Origin, edge.Kind)
		}
		if score < confidence {
			confidence = score
		}
	}
	return confidence
}

func pathKey(path Path) string {
	key := ""
	for _, node := range path.Nodes {
		key += node + "\x00"
	}
	return key
}

func extendPath(path Path, edge *basetypes.Edge, node string) Path {
	nodes := append(append([]string(nil), path.Nodes...), node)
	edges := append(append([]*basetypes.Edge(nil), path.Edges...), edge)
	return Path{Nodes: nodes, Edges: edges}
}

func reversePath(path Path) Path {
	nodes := make([]string, len(path.Nodes))
	for i := range path.Nodes {
		nodes[len(path.Nodes)-1-i] = path.Nodes[i]
	}
	edges := make([]*basetypes.Edge, len(path.Edges))
	for i := range path.Edges {
		edges[len(path.Edges)-1-i] = path.Edges[i]
	}
	return Path{Nodes: nodes, Edges: edges}
}

func combinePaths(left, right Path) Path {
	right = reversePath(right)
	nodes := append(append([]string(nil), left.Nodes...), right.Nodes[1:]...)
	edges := append(append([]*basetypes.Edge(nil), left.Edges...), right.Edges...)
	return Path{Nodes: nodes, Edges: edges}
}
