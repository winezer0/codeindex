package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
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

type rankedPath struct {
	path       Path
	key        string
	confidence float64
}

// betterRankedPath compares precomputed identities without serializing inside sort.
func betterRankedPath(candidate, current rankedPath, mode ReturnMode) bool {
	if len(candidate.path.Edges) != len(current.path.Edges) {
		return len(candidate.path.Edges) < len(current.path.Edges)
	}
	if mode != querypolicy.ReturnShortestPair && candidate.confidence != current.confidence {
		return candidate.confidence > current.confidence
	}
	return candidate.key < current.key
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

// pathKey validates the complete ordered evidence identity outside a query cache.
func pathKey(path Path) (string, error) {
	return newEdgeIdentityCache().pathKey(path)
}

// pathKey reuses edge identities when many paths share the same immutable evidence.
func (c *edgeIdentityCache) pathKey(path Path) (string, error) {
	parts := make([]string, 1, len(path.Edges)+1)
	parts[0] = edgeidentity.Sequence(path.Nodes...)
	for _, edge := range path.Edges {
		identity, err := c.key(edge, false)
		if err != nil {
			return "", err
		}
		parts = append(parts, identity)
	}
	return edgeidentity.Sequence(parts...), nil
}

// rankPaths calculates identities once before any selection or sorting.
func (c *edgeIdentityCache) rankPaths(paths []Path) ([]rankedPath, error) {
	result := make([]rankedPath, 0, len(paths))
	for _, path := range paths {
		key, err := c.pathKey(path)
		if err != nil {
			return nil, err
		}
		result = append(result, rankedPath{path: path, key: key, confidence: pathConfidence(path)})
	}
	return result, nil
}
func extendPath(path Path, edge *basetypes.Edge, node string) Path {
	nodes := append(append([]string(nil), path.Nodes...), node)
	edges := append(append([]*basetypes.Edge(nil), path.Edges...), edge)
	contexts := append(append([]RelationContext(nil), path.RelationContexts...), relationContext(edge))
	state := path.State
	if state == "" {
		state = querypolicy.StateResolved
	}
	if edgeState := ResolutionStateOf(edge); edgeState == querypolicy.StatePotential {
		state = querypolicy.StatePotential
	} else if edgeState == querypolicy.StateUnresolved && state != querypolicy.StatePotential {
		state = querypolicy.StateUnresolved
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
	if right.State == querypolicy.StatePotential || state == querypolicy.StatePotential {
		state = querypolicy.StatePotential
	} else if right.State == querypolicy.StateUnresolved || state == querypolicy.StateUnresolved {
		state = querypolicy.StateUnresolved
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
		if repoutils.IsUnresolvedEdgeTarget(edge) {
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
	left.ReadEdges += right.ReadEdges
	left.EvaluatedEdges += right.EvaluatedEdges
	left.MaterializedEdges += right.MaterializedEdges
	if right.MaxFanout > left.MaxFanout {
		left.MaxFanout = right.MaxFanout
	}
	left.TruncationReasons = append(left.TruncationReasons, right.TruncationReasons...)
	return left
}

func reconcileSourceBindingGaps(result *QueryResult, profile basetypes.FlowProfile) {
	if result == nil || profile != basetypes.FlowTaint || len(result.Gaps) == 0 || len(result.Paths) == 0 {
		return
	}
	kept := result.Gaps[:0]
	ignored := 0
	for _, gap := range result.Gaps {
		if isAlternativeTaintBranchGap(gap.Code) && hasBoundPathForPair(result.Paths, gap.From, gap.To) {
			ignored++
			continue
		}
		kept = append(kept, gap)
	}
	result.Gaps = kept
	if ignored > 0 {
		result.Diagnostics = append(result.Diagnostics, QueryDiagnostic{
			Code:    diagnosticSourceBindingBranchIgnored,
			Message: "unbound or conflicting branches were excluded because a fully bound path exists",
			Count:   ignored,
		})
	}
}

func isAlternativeTaintBranchGap(code string) bool {
	switch code {
	case gapSourceBindingMissing, gapCallSiteMissing, gapCallSiteConflict, gapSlotConflict, gapScopeConflict, gapInvalidRouteBinding, gapAsyncContextUnsupported, basetypes.GapCallbackContextUnsupported, gapMemoryBindingMissing, gapFieldBindingMissing, gapContainerBindingMissing, analysiscontract.GapAccessValueFlowUnproven:
		return true
	default:
		return false
	}
}

func hasBoundPathForPair(paths []Path, source, target string) bool {
	for _, path := range paths {
		if len(path.Nodes) == 0 || path.Nodes[0] != source || path.Nodes[len(path.Nodes)-1] != target {
			continue
		}
		if pathHasSourceBinding(path) {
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
	cache := newEdgeIdentityCache()
	ranked, err := cache.rankPaths(result.Paths)
	if err != nil {
		result.Error = err
		return result
	}
	for _, path := range ranked {
		seen[path.key] = struct{}{}
	}
	additional, err := cache.rankPaths(part.Paths)
	if err != nil {
		result.Error = err
		return result
	}
	for _, path := range additional {
		if _, exists := seen[path.key]; exists {
			continue
		}
		if len(ranked) >= policy.Budget.MaxPaths {
			result.Truncated = true
			break
		}
		seen[path.key] = struct{}{}
		ranked = append(ranked, path)
		result.Reachable = append(result.Reachable, path.path.Nodes[len(path.path.Nodes)-1])
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return betterRankedPath(ranked[i], ranked[j], policy.ReturnMode)
	})
	result.Paths = make([]Path, len(ranked))
	for index, path := range ranked {
		result.Paths[index] = path.path
	}
	return result
}

func cloneStringSet(values map[string]struct{}) map[string]struct{} {
	clone := make(map[string]struct{}, len(values)+1)
	for value := range values {
		clone[value] = struct{}{}
	}
	return clone
}
