package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func minConfidence(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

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
		score := basetypes.OriginScore(edge.Origin)
		if score < confidence {
			confidence = score
		}
	}
	return confidence
}

// PathConfidence returns the weakest edge confidence in one path.
func PathConfidence(path Path) float64 {
	return pathConfidence(path)
}
func pathKey(path Path) string {
	key := ""
	for index, node := range path.Nodes {
		key += node + "\x00"
		if index < len(path.Edges) && path.Edges[index] != nil {
			key += string(path.Edges[index].Kind) + "\x01"
		}
	}
	return key
}
func extendPath(path Path, edge *basetypes.Edge, node string) Path {
	nodes := append(append([]string(nil), path.Nodes...), node)
	edges := append(append([]*basetypes.Edge(nil), path.Edges...), edge)
	contexts := append(append([]RelationContext(nil), path.RelationContexts...), relationContext(edge))
	state := path.State
	if state == "" {
		state = StateResolved
	}
	if edgeState := ResolutionStateOf(edge); edgeState == StateCandidate {
		state = StateCandidate
	} else if edgeState == StateUnresolved && state != StateCandidate {
		state = StateUnresolved
	}
	return Path{Nodes: nodes, Edges: edges, RelationContexts: contexts, Confidence: path.Confidence, State: state}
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
	contexts := make([]RelationContext, len(path.RelationContexts))
	for i := range path.RelationContexts {
		contexts[len(path.RelationContexts)-1-i] = path.RelationContexts[i]
	}
	return Path{Nodes: nodes, Edges: edges, RelationContexts: contexts, Confidence: path.Confidence, State: path.State}
}
func combinePaths(left, right Path) Path {
	right = reversePath(right)
	nodes := append(append([]string(nil), left.Nodes...), right.Nodes[1:]...)
	edges := append(append([]*basetypes.Edge(nil), left.Edges...), right.Edges...)
	contexts := append(append([]RelationContext(nil), left.RelationContexts...), right.RelationContexts...)
	state := left.State
	if right.State == StateCandidate || state == StateCandidate {
		state = StateCandidate
	} else if right.State == StateUnresolved || state == StateUnresolved {
		state = StateUnresolved
	}
	return Path{Nodes: nodes, Edges: edges, RelationContexts: contexts, Confidence: minConfidence(pathConfidence(left), pathConfidence(right)), State: state}
}
func observeEdges(result *QueryResult, edges []*basetypes.Edge) {
	if result == nil {
		return
	}
	observeStats(&result.Stats, edges)
}
func observeStats(stats *QueryStats, edges []*basetypes.Edge) {
	if stats == nil {
		return
	}
	stats.TraversedEdges += len(edges)
	if len(edges) > stats.MaxFanout {
		stats.MaxFanout = len(edges)
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if repoutils.IsUnresolvedTarget(edge.To) {
			stats.UnresolvedEdges++
		}
		if basetypes.IsProjectionEdge(edge.Kind) {
			stats.ProjectionEdges++
		}
	}
}
func mergeQueryStats(left, right QueryStats) QueryStats {
	left.VisitedStates += right.VisitedStates
	left.TraversedEdges += right.TraversedEdges
	left.ExpandedEdgeKinds += right.ExpandedEdgeKinds
	left.UnresolvedEdges += right.UnresolvedEdges
	left.ProjectionEdges += right.ProjectionEdges
	left.CandidateBranches += right.CandidateBranches
	if right.MaxFanout > left.MaxFanout {
		left.MaxFanout = right.MaxFanout
	}
	left.TruncationReasons = append(left.TruncationReasons, right.TruncationReasons...)
	return left
}
