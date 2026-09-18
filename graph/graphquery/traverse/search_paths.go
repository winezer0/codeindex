package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

type pathState struct {
	node  string
	root  string
	path  Path
	seen  map[string]struct{}
	depth int
}

// enumerateForward returns multiple source-to-target or source-to-leaf paths.
func (e *Engine) enumerateForward(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	return e.enumerateRoots(ctx, starts, stringSet(targets), false, policy)
}

// enumerateReverse returns multiple source-to-sink paths while starting from sinks.
func (e *Engine) enumerateReverse(ctx context.Context, sinks, sources []string, policy Policy) QueryResult {
	return e.enumerateRoots(ctx, sinks, stringSet(sources), true, policy)
}

// enumerateBetween returns multiple paths for every requested source/sink pair.
func (e *Engine) enumerateBetween(ctx context.Context, starts, targets []string, policy Policy) QueryResult {
	return e.enumerateRoots(ctx, starts, stringSet(targets), false, policy)
}

func (e *Engine) enumerateRoots(ctx context.Context, roots []string, targets map[string]struct{}, reverse bool, policy Policy) QueryResult {
	result := QueryResult{}
	frontier := initialPathStates(roots)
	if len(frontier) == 0 {
		return result
	}
	processedStates := 0
	discovered := stringSet(roots)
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
		expandableIDs := expandablePathStateNodeIDs(current, targets, policy.Budget.MaxDepth)
		edgesByNode := make(map[string][]*basetypes.Edge, len(expandableIDs))
		if len(expandableIDs) > 0 {
			var err error
			edgesByNode, err = e.traversalEdgesBatch(ctx, expandableIDs, reverse, policy)
			if err != nil {
				result.Error = err
				return result
			}
			edgesByNode, err = e.scopeTraversalEdges(ctx, edgesByNode, reverse, policy.Scope, policy.TraversalBoundary)
			if err != nil {
				result.Error = err
				return result
			}
		}
		stop := false
		for _, state := range current {
			processedStates++
			edges := edgesByNode[state.node]
			if policy.Profile == basetypes.FlowTaint {
				filtered, filterErr := e.filterTaintBindingEdges(ctx, state, edges)
				if filterErr != nil {
					result.Error = filterErr
					return result
				}
				edges = filtered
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
			for _, edge := range edges {
				if edge != nil {
					discovered[edge.From] = struct{}{}
					discovered[edge.To] = struct{}{}
				}
			}
			if e.recordEnumeratedPath(&result, state, targets, len(edges) == 0, reverse, policy) {
				continue
			}
			frontier = append(frontier, nextPathStates(state, edges, reverse)...)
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
	return result
}

// filterTaintBindingEdges prevents a shared callable node from binding a
// return value to a different caller's local. The owner is established by the
// persisted member_of fact; missing ownership is kept as a gap rather than
// promoted to a verified taint transition.
func (e *Engine) filterTaintBindingEdges(ctx context.Context, state pathState, edges []*basetypes.Edge) ([]*basetypes.Edge, error) {
	if len(edges) == 0 || e == nil || e.view == nil {
		return edges, nil
	}
	targets := make([]string, 0)
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeReturnsTo && edge.To != "" && !basetypes.IsUnresolvedTarget(edge.To) {
			targets = append(targets, edge.To)
		}
	}
	if len(targets) == 0 {
		return edges, nil
	}
	owners, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, e.view.ContextReader(), uniqueStrings(targets))
	if err != nil {
		return nil, err
	}
	filtered := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || basetypes.IsUnresolvedTarget(edge.To) {
			filtered = append(filtered, edge)
			continue
		}
		if returnTargetOwnedByPath(state.path, owners[edge.To]) {
			filtered = append(filtered, edge)
		}
	}
	return filtered, nil
}

func returnTargetOwnedByPath(path Path, ownerEdges []*basetypes.Edge) bool {
	for _, edge := range ownerEdges {
		if edge == nil || edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		for _, nodeID := range path.Nodes {
			if nodeID == edge.To {
				return true
			}
		}
	}
	return false
}

func (e *Engine) scopeTraversalEdges(ctx context.Context, edgesByNode map[string][]*basetypes.Edge, reverse bool, scope querypolicy.GraphScope, boundary querypolicy.TraversalBoundary) (map[string][]*basetypes.Edge, error) {
	if scope == (querypolicy.GraphScope{}) && boundary == (querypolicy.TraversalBoundary{}) {
		return edgesByNode, nil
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
		return nil, err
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
			}
		}
		edgesByNode[nodeID] = filtered
	}
	return edgesByNode, nil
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
			result = append(result, pathState{node: root, root: root, path: Path{Nodes: []string{root}}, seen: map[string]struct{}{root: {}}})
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

func nextPathStates(state pathState, edges []*basetypes.Edge, reverse bool) []pathState {
	result := make([]pathState, 0, len(edges))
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
		result = append(result, pathState{node: next, root: state.root, path: extendPath(state.path, edge, next), seen: seen, depth: state.depth + 1})
	}
	return result
}

func (e *Engine) traversalEdgesBatch(ctx context.Context, nodeIDs []string, reverse bool, policy Policy) (map[string][]*basetypes.Edge, error) {
	if reverse {
		return e.view.IncomingContextBatch(ctx, nodeIDs, policy)
	}
	return e.view.OutgoingContextBatch(ctx, nodeIDs, policy)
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
		if policy.Profile == basetypes.FlowTaint && isContractSource(state.root) && !pathHasSourceBinding(state.path) {
			result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: "source_binding_missing", From: state.root, To: state.node})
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
	if policy.Profile == basetypes.FlowTaint && isContractSource(state.root) && !pathHasSourceBinding(state.path) {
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

func isContractSource(nodeID string) bool {
	return basetypes.ToNodeFromID(nodeID).NodeKind == basetypes.KindContract
}

func pathHasSourceBinding(path Path) bool {
	for _, edge := range path.Edges {
		if edge == nil || edge.Meta == nil {
			continue
		}
		category, _ := edge.Meta[basetypes.MetaSemanticCategory].(string)
		switch category {
		case "query_get", "form_value", "path_value", "header_value", "request_binding":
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
