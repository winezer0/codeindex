package traverse

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

const (
	gapSourceBindingMissing              = graphquery.GapSourceBindingMissing
	gapCallSiteMissing                   = graphquery.GapCallSiteMissing
	gapCallSiteConflict                  = graphquery.GapCallSiteConflict
	gapSlotConflict                      = graphquery.GapSlotConflict
	gapScopeConflict                     = graphquery.GapScopeConflict
	gapInvalidRouteBinding               = graphquery.GapInvalidRouteBinding
	gapAsyncContextUnsupported           = graphquery.GapAsyncContextUnsupported
	gapMemoryBindingMissing              = graphquery.GapMemoryBindingMissing
	gapFieldBindingMissing               = graphquery.GapFieldBindingMissing
	gapContainerBindingMissing           = graphquery.GapContainerBindingMissing
	diagnosticSourceBindingBranchIgnored = "source_binding_branch_ignored"
)

type pathState struct {
	stopReason string
	node       string
	root       string
	path       Path
	seen       map[string]struct{}
	depth      int
	source     taintSourceBinding
	callFrames []taintCallFrame
	framework  basetypes.FrameworkBinding
}

// enumerateForward returns multiple source-to-target or source-to-leaf paths.
func (e *Engine) enumerateForward(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	return e.enumerateRoots(ctx, starts, stringSet(targets), false, policy)
}

// enumerateReverse keeps bounded pair verification forward, while one-sided
// taint exploration starts at the selected sinks and follows incoming edges.
func (e *Engine) enumerateReverse(ctx context.Context, sinks, sources []string, policy Policy) QueryResult {
	if policy.Profile == basetypes.FlowTaint && len(sources) > 0 {
		return e.enumerateRoots(ctx, sources, stringSet(sinks), false, policy)
	}
	return e.enumerateRoots(ctx, sinks, stringSet(sources), true, policy)
}

// enumerateBetween returns multiple paths for every requested source/sink pair.
func (e *Engine) enumerateBetween(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	return e.enumerateRoots(ctx, starts, stringSet(targets), false, policy)
}

func (e *Engine) enumerateRoots(ctx context.Context, roots []string, targets map[string]struct{}, reverse bool, policy Policy) QueryResult {
	policy.PreferBoundaryPaths = policy.PreferBoundaryPaths && reverse && len(targets) == 0 && policy.Profile == basetypes.FlowCall
	result := QueryResult{}
	neighborhood := newNeighborhoodEvidence(len(targets) == 0)
	result.RootEdges = neighborhood.edges
	frontier := initialPathStates(roots)
	if len(frontier) == 0 {
		return result
	}
	processedStates := 0
	discovered := stringSet(roots)
	var bindingGaps queryGapCollection
	consistency := newCallConsistency(e.view, policy)
	adjacency := newTraversalAdjacency()
	recorder := pathRecorder{ctx: ctx, view: e.view, targets: targets, reverse: reverse, policy: policy, boundaries: stringSet(policy.BoundaryNodeIDs)}
	if policy.Profile == basetypes.FlowTaint {
		recorder.contractRoots = make(map[string]bool)
	}
	for len(frontier) > 0 && processedStates < policy.Budget.MaxStates {
		if cancelled(ctx) {
			recordQueryBound(&result, graphquery.TruncationCancelled, 0)
			break
		}
		remainingStates := policy.Budget.MaxStates - processedStates
		remainingEdges := policy.Budget.MaxEdges - result.Stats.TraversedEdges
		if remainingStates <= 0 || remainingEdges <= 0 {
			recordQueryBound(&result, graphquery.TruncationMaxEdges, 0)
			break
		}
		current := frontier
		frontier = nil
		if len(current) > remainingStates {
			frontier = append(frontier, current[remainingStates:]...)
			current = current[:remainingStates]
		}
		batchSize := traversalBatchSize(len(current), remainingStates, remainingEdges)
		if batchSize < len(current) {
			frontier = append(frontier, current[batchSize:]...)
			current = current[:batchSize]
		}
		if policy.Profile == basetypes.FlowTaint {
			gaps, err := e.valueFlowCompletenessGapsForStates(ctx, current)
			if err != nil {
				result.Error = err
				return result
			}
			for _, gap := range gaps {
				bindingGaps.add(gap)
			}
		}
		if policy.PreferBoundaryPaths && policy.BoundaryClassifier != nil {
			boundaries, err := policy.BoundaryClassifier(ctx, pathStateNodeIDs(current))
			if err != nil {
				result.Error = err
				return result
			}
			for id, boundary := range boundaries {
				if boundary {
					recorder.boundaries[id] = struct{}{}
				}
			}
		}
		expandableIDs := expandablePathStateNodeIDs(current, targets, policy.Budget.MaxDepth)
		if len(targets) == 0 {
			expandableIDs = withoutBoundaryNodes(expandableIDs, recorder.boundaries)
		}
		edgesByNode, scopeRejected, err := adjacency.read(ctx, e, expandableIDs, reverse, policy)
		if err != nil {
			result.Error = err
			return result
		}
		stop := false
		for index, state := range current {
			processedStates++
			if state.depth == 0 && policy.Profile == basetypes.FlowTaint {
				kind, err := consistency.resolvedNodeKind(ctx, state.root)
				if err != nil {
					result.Error = err
					return result
				}
				if kind == basetypes.KindContract {
					recorder.contractRoots[state.root] = true
				}
			}
			if state.depth > result.Truncation.Depth {
				result.Truncation.Depth = state.depth
			}
			edges := edgesByNode[state.node]
			if len(edges) > 0 {
				// Projected dispatch edges follow persisted facts, so a forward projection-only frontier needs no callsite check.
				projectionOnly := edges[0] != nil && edges[0].Kind == basetypes.EdgeMethodDispatchTo
				if !projectionOnly || reverse && e.view.isDispatchDeclaration(state.node, policy) {
					edges, err = recorder.filterSupersededDispatchCalls(ctx, state, edges, reverse)
					if err != nil {
						result.Error = err
						return result
					}
				}
			}
			if policy.Profile == basetypes.FlowTaint {
				var gaps []bindingGap
				var err error
				edges, gaps, err = consistency.filter(ctx, edges)
				if err != nil {
					result.Error = err
					return result
				}
				for _, gap := range gaps {
					bindingGaps.add(QueryGap{Code: gap.Code, From: state.root, BreakpointNodeID: state.node, PrefixNodeIDs: append([]string(nil), state.path.Nodes...), BoundaryEdge: gap.Edge})
				}
				siblingReturn, err := consistency.siblingReturn(ctx, state, edges, reverse)
				if err != nil {
					result.Error = err
					return result
				}
				edges, gaps = filterTaintBindingEdgesWithEvidence(state, edges, reverse, policy, siblingReturn)
				for _, gap := range gaps {
					nature, err := consistency.accessDiagnosticNature(ctx, gap, state, reverse)
					if err != nil {
						result.Error = err
						return result
					}
					bindingGaps.add(QueryGap{Nature: nature, Code: gap.Code, From: state.root, BreakpointNodeID: state.node, PrefixNodeIDs: append([]string(nil), state.path.Nodes...), BoundaryEdge: gap.Edge})
				}
				if scopeRejected[state.node] {
					bindingGaps.add(QueryGap{Code: gapScopeConflict, From: state.root, BreakpointNodeID: state.node, PrefixNodeIDs: append([]string(nil), state.path.Nodes...)})
				}
			}
			remainingEdges := policy.Budget.MaxEdges - result.Stats.TraversedEdges
			if remainingEdges <= 0 {
				recordQueryBound(&result, graphquery.TruncationMaxEdges, 0)
				frontier = append(frontier, current[index:]...)
				stop = true
				break
			}
			if len(edges) > remainingEdges {
				recordQueryBound(&result, graphquery.TruncationMaxEdges, result.Stats.TraversedEdges+len(edges))
				if len(edges) > policy.Budget.MaxFanout {
					recordQueryBound(&result, graphquery.TruncationFanoutBudget, len(edges))
				}
				edges = edges[:remainingEdges]
			}
			observeEdges(&result, edges)
			if len(edges) > policy.Budget.MaxFanout {
				recordQueryBound(&result, graphquery.TruncationFanoutBudget, len(edges))
				edges = edges[:policy.Budget.MaxFanout]
			}
			_, atBoundary := recorder.boundaries[state.node]
			if state.stopReason == analysiscontract.GapCandidateIdentityUnproven {
				recorder.record(&result, state, true)
			} else if len(targets) == 0 && atBoundary && state.depth > 0 {
				recorder.record(&result, state, true)
			} else if state.depth >= policy.Budget.MaxDepth {
				if _, terminal := targets[state.node]; !terminal {
					recordQueryBound(&result, graphquery.TruncationMaxDepth, 0)
				}
				state.stopReason = graphquery.TruncationMaxDepth
				recorder.record(&result, state, true)
			} else {
				neighborhood.observe(state.root, edges)
				for _, edge := range edges {
					if edge != nil {
						discovered[edge.From] = struct{}{}
						discovered[edge.To] = struct{}{}
					}
				}
				if !recorder.record(&result, state, len(edges) == 0) {
					next := nextPathStates(state, edges, reverse, policy, &result)
					recorder.recordCycle(&result, state, len(edges), len(next))
					frontier = append(frontier, next...)
				}
			}
			if (len(targets) == 0 || policy.ReturnMode == querypolicy.ReturnTopPaths) && len(result.Paths) >= policy.Budget.MaxPaths && (len(frontier) > 0 || index+1 < len(current)) {
				recordQueryBound(&result, graphquery.TruncationPathBudget, 0)
				frontier = append(frontier, current[index+1:]...)
				stop = true
				break
			}
		}
		if stop {
			break
		}
		frontier = interleavePathStatesByRoot(frontier)
	}
	if len(frontier) > 0 {
		if processedStates >= policy.Budget.MaxStates {
			recordQueryBound(&result, graphquery.TruncationStateBudget, processedStates+len(frontier))
		}
		if len(targets) == 0 {
			for _, state := range frontier {
				if len(result.Paths) >= policy.Budget.MaxPaths {
					break
				}
				if len(result.Stats.TruncationReasons) > 0 {
					state.stopReason = result.Stats.TruncationReasons[len(result.Stats.TruncationReasons)-1]
				}
				recorder.record(&result, state, true)
				if len(result.Paths) >= policy.Budget.MaxPaths {
					break
				}
			}
		}
	}
	recorder.finish(&result)
	result.Visited = len(discovered)
	result.Stats.VisitedStates = result.Visited
	mergedGaps := queryGapCollection{values: result.Gaps}
	for _, gap := range bindingGaps.values {
		mergedGaps.add(gap)
	}
	result.Gaps = mergedGaps.values
	if policy.Profile == basetypes.FlowTaint {
		result.Gaps = filterTargetOriginGaps(result.Gaps, result.Paths, reverse, policy.TargetOrigins)
	}
	return result
}

// withoutBoundaryNodes avoids reading callers beyond an already identified execution boundary.
func withoutBoundaryNodes(ids []string, boundaries map[string]struct{}) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, boundary := boundaries[id]; !boundary {
			result = append(result, id)
		}
	}
	return result
}

func (e *Engine) scopeTraversalEdges(ctx context.Context, edgesByNode map[string][]*basetypes.Edge, reverse bool, scope querypolicy.GraphScope, boundary querypolicy.TraversalBoundary) (map[string][]*basetypes.Edge, map[string]bool, error) {
	rejected := make(map[string]bool)
	if scope == (querypolicy.GraphScope{}) && boundary == (querypolicy.TraversalBoundary{}) {
		return edgesByNode, rejected, nil
	}
	ids := make([]string, 0)
	for nodeID, edges := range edgesByNode {
		ids = append(ids, nodeID)
		for _, edge := range edges {
			if edge == nil || unresolvedTraversalDestination(edge, reverse) {
				continue
			}
			id := edge.To
			if reverse {
				id = edge.From
			}
			if id != "" {
				ids = append(ids, id)
			}
		}
	}
	nodes, err := e.view.ContextReader().GetNodesByIDsContext(ctx, uniqueStrings(ids))
	if err != nil {
		return nil, nil, err
	}
	for nodeID, edges := range edgesByNode {
		filtered := edges[:0]
		for _, edge := range edges {
			if edge == nil {
				continue
			}
			id := edge.To
			if reverse {
				id = edge.From
			}
			if unresolvedTraversalDestination(edge, reverse) || traversalEdgeAllowed(nodes[nodeID], nodes[id], edge, scope, boundary) {
				filtered = append(filtered, edge)
			} else if !nodeMatchesGraphScope(nodes[id], scope) {
				rejected[nodeID] = true
			}
		}
		edgesByNode[nodeID] = filtered
	}
	return edgesByNode, rejected, nil
}

// unresolvedTraversalDestination keeps diagnostic boundaries independent of node row availability.
func unresolvedTraversalDestination(edge *basetypes.Edge, reverse bool) bool {
	if reverse {
		_, unresolved := edge.UnresolvedSourceInfo()
		return unresolved
	}
	return edge.HasUnresolvedTarget()
}

func traversalEdgeAllowed(current, next *basetypes.Node, edge *basetypes.Edge, scope querypolicy.GraphScope, boundary querypolicy.TraversalBoundary) bool {
	if !nodeMatchesGraphScope(next, scope) {
		return false
	}
	if boundary.ProjectionNodes == querypolicy.BoundaryDeny && basetypes.IsProjectionEdge(edge.Kind) {
		return false
	}
	if boundary.ContractNodes == querypolicy.BoundaryDeny && next.Kind == basetypes.KindContract {
		return false
	}
	if boundary.StandardLibrary == querypolicy.BoundaryDeny && next.ModuleClass == basetypes.ModuleStandardLibrary {
		return false
	}
	if boundary.ExternalModules == querypolicy.BoundaryDeny && basetypes.IsExternalNode(next) && next.ModuleClass != basetypes.ModuleStandardLibrary {
		return false
	}
	if boundary.SyntheticNodes == querypolicy.BoundaryDeny && (next.DeclarationOrigin == basetypes.DeclarationSynthetic || basetypes.IsSyntheticFilePath(next.FilePath)) {
		return false
	}
	return boundary.CrossLanguage != querypolicy.BoundaryDeny || current == nil || current.Language == "" || next.Language == "" || current.Language == next.Language
}

func nodeMatchesGraphScope(node *basetypes.Node, scope querypolicy.GraphScope) bool {
	return node != nil &&
		(scope.WorkspaceID == "" || node.WorkspaceID == scope.WorkspaceID) &&
		(scope.RepoPrefix == "" || node.RepoPrefix == scope.RepoPrefix) &&
		(scope.ProjectID == "" || node.ProjectID == scope.ProjectID) &&
		(scope.ScopeID == "" || node.ScopeID == scope.ScopeID)
}

func traversalBatchSize(frontier, remainingStates, remainingEdges int) int {
	if frontier <= 0 || remainingStates <= 0 || remainingEdges <= 0 {
		return 0
	}
	size := frontier
	for _, limit := range []int{256, remainingStates, remainingEdges} {
		if limit > 0 && size > limit {
			size = limit
		}
	}
	if size < 1 && frontier > 0 {
		return 1
	}
	return size
}

func initialPathStates(roots []string) []pathState {
	unique := uniqueStrings(roots)
	result := make([]pathState, 0, len(unique))
	for _, root := range unique {
		if root != "" {
			result = append(result, pathState{node: root, root: root, path: Path{Nodes: []string{root}}, seen: map[string]struct{}{taintStateIdentity(root, nil, basetypes.FrameworkBinding{}): {}}})
		}
	}
	return result
}

func interleavePathStatesByRoot(states []pathState) []pathState {
	if len(states) < 2 {
		return states
	}
	order := make([]string, 0)
	groups := make(map[string][]pathState)
	for _, state := range states {
		if _, ok := groups[state.root]; !ok {
			order = append(order, state.root)
		}
		groups[state.root] = append(groups[state.root], state)
	}
	result := make([]pathState, 0, len(states))
	for len(result) < len(states) {
		for _, root := range order {
			group := groups[root]
			if len(group) == 0 {
				continue
			}
			result = append(result, group[0])
			groups[root] = group[1:]
		}
	}
	return result
}

func pathStateNodeIDs(states []pathState) []string {
	result := make([]string, 0, len(states))
	seen := make(map[string]struct{}, len(states))
	for _, state := range states {
		if _, ok := seen[state.node]; !ok {
			seen[state.node] = struct{}{}
			result = append(result, state.node)
		}
	}
	return result
}

func expandablePathStateNodeIDs(states []pathState, targets map[string]struct{}, maxDepth int) []string {
	result := make([]pathState, 0, len(states))
	for _, state := range states {
		if state.depth >= maxDepth || state.stopReason == analysiscontract.GapCandidateIdentityUnproven {
			continue
		}
		if state.depth > 0 {
			if len(targets) == 1 {
				if _, terminal := targets[state.node]; terminal {
					continue
				}
			}
		}
		result = append(result, state)
	}
	return pathStateNodeIDs(result)
}

func (e *Engine) traversalEdgesBatch(ctx context.Context, nodeIDs []string, reverse bool, policy Policy) (map[string][]*basetypes.Edge, error) {
	if reverse {
		return e.view.IncomingContextBatch(ctx, nodeIDs, policy)
	}
	return e.view.OutgoingContextBatch(ctx, nodeIDs, policy)
}
