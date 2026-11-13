package traverse

import (
	"context"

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
	for len(frontier) > 0 && processedStates < policy.Budget.MaxStates {
		if cancelled(ctx) {
			result.Truncated = true
			break
		}
		remainingStates := policy.Budget.MaxStates - processedStates
		remainingEdges := policy.Budget.MaxEdges - result.Stats.TraversedEdges
		if remainingStates <= 0 || remainingEdges <= 0 {
			result.Truncated = true
			break
		}
		current := frontier
		frontier = nil
		if len(current) > remainingStates {
			current = current[:remainingStates]
			result.Truncated = true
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
		expandableIDs := expandablePathStateNodeIDs(current, targets, policy.Budget.MaxDepth)
		edgesByNode := make(map[string][]*basetypes.Edge, len(expandableIDs))
		scopeRejected := make(map[string]bool)
		if len(expandableIDs) > 0 {
			var err error
			edgesByNode, err = e.traversalEdgesBatch(ctx, expandableIDs, reverse, policy)
			if err != nil {
				result.Error = err
				return result
			}
			edgesByNode, scopeRejected, err = e.scopeTraversalEdges(ctx, edgesByNode, reverse, policy.Scope, policy.TraversalBoundary)
			if err != nil {
				result.Error = err
				return result
			}
		}
		if policy.Profile == basetypes.FlowCall {
			for nodeID, edges := range edgesByNode {
				converged, err := identityCache(ctx).retain(edges, true)
				if err != nil {
					result.Error = err
					return result
				}
				edgesByNode[nodeID] = converged
			}
		}
		stop := false
		for _, state := range current {
			processedStates++
			if state.depth > result.Truncation.Depth {
				result.Truncation.Depth = state.depth
			}
			edges := edgesByNode[state.node]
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
				edges, gaps = filterTaintBindingEdgesWithEvidence(state, edges, reverse, policy)
				for _, gap := range gaps {
						bindingGaps.add(QueryGap{Nature: consistency.accessDiagnosticNature(gap, state, reverse), Code: gap.Code, From: state.root, BreakpointNodeID: state.node, PrefixNodeIDs: append([]string(nil), state.path.Nodes...), BoundaryEdge: gap.Edge})
				}
				if scopeRejected[state.node] {
					bindingGaps.add(QueryGap{Code: gapScopeConflict, From: state.root, BreakpointNodeID: state.node, PrefixNodeIDs: append([]string(nil), state.path.Nodes...)})
				}
			}
			remainingEdges := policy.Budget.MaxEdges - result.Stats.TraversedEdges
			if remainingEdges <= 0 {
				result.Truncated = true
				stop = true
				break
			}
			if len(edges) > remainingEdges {
				edges = edges[:remainingEdges]
				result.Truncated = true
			}
			observeEdges(&result, edges)
			if state.depth >= policy.Budget.MaxDepth {
				result.Truncated = true
				e.recordEnumeratedPath(&result, state, targets, true, reverse, policy)
				continue
			}
			if len(edges) > policy.Budget.MaxFanout {
				edges = edges[:policy.Budget.MaxFanout]
				result.Truncated = true
			}
			neighborhood.observe(state.root, edges)
			for _, edge := range edges {
				if edge != nil {
					discovered[edge.From] = struct{}{}
					discovered[edge.To] = struct{}{}
				}
			}
			if e.recordEnumeratedPath(&result, state, targets, len(edges) == 0, reverse, policy) {
				continue
			}
			frontier = append(frontier, nextPathStates(state, edges, reverse, policy)...)
			if len(result.Paths) >= policy.Budget.MaxPaths {
				result.Truncated = result.Truncated || len(frontier) > 0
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
		result.Truncated = true
		if len(targets) == 0 {
			for _, state := range frontier {
				e.recordEnumeratedPath(&result, state, targets, true, reverse, policy)
				if len(result.Paths) >= policy.Budget.MaxPaths {
					break
				}
			}
		}
	}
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

func (e *Engine) scopeTraversalEdges(ctx context.Context, edgesByNode map[string][]*basetypes.Edge, reverse bool, scope querypolicy.GraphScope, boundary querypolicy.TraversalBoundary) (map[string][]*basetypes.Edge, map[string]bool, error) {
	rejected := make(map[string]bool)
	if scope == (querypolicy.GraphScope{}) && boundary == (querypolicy.TraversalBoundary{}) {
		return edgesByNode, rejected, nil
	}
	ids := make([]string, 0)
	for nodeID, edges := range edgesByNode {
		ids = append(ids, nodeID)
		for _, edge := range edges {
			if edge == nil {
				continue
			}
			id := edge.To
			if reverse {
				id = edge.From
			}
			if id != "" && !basetypes.IsUnresolvedTarget(id) {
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
			if basetypes.IsUnresolvedTarget(id) || traversalEdgeAllowed(nodes[nodeID], nodes[id], edge, scope, boundary) {
				filtered = append(filtered, edge)
			} else if !nodeMatchesGraphScope(nodes[id], scope) {
				rejected[nodeID] = true
			}
		}
		edgesByNode[nodeID] = filtered
	}
	return edgesByNode, rejected, nil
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
		if state.depth >= maxDepth {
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
func (e *Engine) recordEnumeratedPath(result *QueryResult, state pathState, targets map[string]struct{}, leaf, reverse bool, policy Policy) bool {
	if policy.Profile == basetypes.FlowTaint && !pathMatchesTargetOrigins(state.path, reverse, policy.TargetOrigins) {
		if pathEndsAtUnresolved(state.path) {
			result.BoundaryPaths = append(result.BoundaryPaths, state.path)
		}
		return false
	}
	if policy.Profile == basetypes.FlowTaint && !graphquery.HasValueFlowEvidence(state.path) {
		if pathEndsAtUnresolved(state.path) {
			result.BoundaryPaths = append(result.BoundaryPaths, state.path)
		}
		return false
	}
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
		if policy.Profile == basetypes.FlowTaint && isContractSource(state.root) && !state.source.valid() {
			result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: gapSourceBindingMissing, From: state.root, To: state.node})
			return false
		}
		if policy.Profile == basetypes.FlowTaint && !isContractSource(state.root) {
			if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) && !state.source.valid() {
				result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: gapSourceBindingMissing, From: state.root, To: state.node})
				return false
			}
		}
		path := state.path
		if reverse {
			path = reversePath(path)
		}
		if policy.Profile == basetypes.FlowTaint {
			matches, known := targetArgIndexState(path, state.node, policy.TargetArgIndexes)
			if !matches {
				if !known {
					code := gapSlotConflict
					if len(path.Edges) > 0 && targetArgumentCallSiteMissing(path.Edges[len(path.Edges)-1], state.node) {
						code = gapCallSiteMissing
					}
					result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: code, From: state.root, To: state.node, Kind: basetypes.EdgeArgOf})
				}
				return false
			}
		}
		result.Paths = append(result.Paths, path)
		result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
		return len(targets) == 1 && policy.ReturnMode != querypolicy.ReturnTopPaths
	}
	if state.depth == 0 || !leaf {
		return false
	}
	if policy.Profile == basetypes.FlowTaint && isContractSource(state.root) && !state.source.valid() {
		return false
	}
	if policy.Profile == basetypes.FlowTaint && !isContractSource(state.root) {
		if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) && !state.source.valid() {
			return false
		}
	}
	path := state.path
	if reverse {
		path = reversePath(path)
	}
	result.Paths = append(result.Paths, path)
	result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
	return false
}
