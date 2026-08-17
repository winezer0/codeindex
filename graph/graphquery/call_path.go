package graphquery

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CallPathPolicy bounds a call-path query. Only EdgeCalls are traversal edges;
// other edges are retained as Gap evidence.
type CallPathPolicy struct {
	MaxDepth   int
	MaxPaths   int
	ScanBudget int
}

// CallPath is an ordered source-to-target call path.
type CallPath struct {
	Nodes []string
	Edges []*basetypes.Edge
}

// CallPathGap records why traversal could not provide complete reachability
// evidence. A gap never means that the target is confirmed unreachable.
type CallPathGap struct {
	Code       string
	From       string
	To         string
	Kind       basetypes.EdgeKind
	Origin     string
	Tier       string
	Via        string
	Truncated  bool
	LowerBound int
}

// CallPathResult is the backend-neutral result of a bounded call-path query.
type CallPathResult struct {
	Paths      []CallPath
	Gaps       []CallPathGap
	Stats      QueryStats
	Truncated  bool
	LowerBound int
}

// CallPathTracer is shared by MCP and application-level callers.
type CallPathTracer struct {
	reader        graph_store.Reader
	contextReader graph_store.ContextReader
}

// Deprecated: use NewContextCallPathTracer for production queries. This
// constructor cannot propagate backend errors through the legacy Reader API.
func NewCallPathTracer(reader graph_store.Reader) *CallPathTracer {
	return &CallPathTracer{reader: reader}
}

// NewContextCallPathTracer creates a tracer that cannot fall back to
// synchronous Reader calls.
func NewContextCallPathTracer(reader graph_store.ContextReaderV2) *CallPathTracer {
	if reader == nil {
		return &CallPathTracer{}
	}
	return &CallPathTracer{reader: reader, contextReader: reader}
}

// Trace performs a bounded bidirectional search for shortest call paths.
func (t *CallPathTracer) Trace(ctx context.Context, sourceID, targetID string, policy CallPathPolicy) (CallPathResult, error) {
	if t == nil || t.reader == nil {
		return CallPathResult{}, nil
	}
	if err := ctx.Err(); err != nil {
		return CallPathResult{}, err
	}
	policy = normalizeCallPathPolicy(policy)
	result := CallPathResult{}
	seenGaps := make(map[string]struct{})
	addGap := func(g CallPathGap) {
		key := g.Code + "\x00" + g.From + "\x00" + g.To + "\x00" + string(g.Kind)
		if _, ok := seenGaps[key]; ok {
			return
		}
		seenGaps[key] = struct{}{}
		result.Gaps = append(result.Gaps, g)
	}

	source, err := t.node(ctx, sourceID)
	if err != nil {
		return result, err
	}
	if source == nil {
		addGap(CallPathGap{Code: "source_not_found", From: sourceID})
		return result, nil
	}
	result.Stats.VisitedStates = 1
	target, err := t.node(ctx, targetID)
	if err != nil {
		return result, err
	}
	if target == nil {
		addGap(CallPathGap{Code: "target_not_found", To: targetID})
		return result, nil
	}
	if sourceID == targetID {
		result.Paths = []CallPath{{Nodes: []string{sourceID}}}
		result.LowerBound = 0
		return result, nil
	}

	best, forward, reverse, forwardParents, reverseNext, err := t.bidirectional(ctx, sourceID, targetID, policy, &result, addGap)
	if err != nil {
		return result, err
	}
	if best < 0 {
		if !result.Truncated {
			addGap(CallPathGap{Code: "no_path_within_bounds", From: sourceID, To: targetID})
		}
		result.Truncated = result.Truncated || len(result.Gaps) > 0 && hasTruncationGap(result.Gaps)
		return result, nil
	}
	result.LowerBound = best
	paths := enumerateShortestPaths(sourceID, targetID, best, forward, reverse, forwardParents, reverseNext, policy.MaxPaths)
	result.Paths = paths
	if len(paths) >= policy.MaxPaths {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "limit")
		addGap(CallPathGap{Code: "path_limit", From: sourceID, To: targetID, Truncated: true, LowerBound: best})
	}
	return result, nil
}

func normalizeCallPathPolicy(policy CallPathPolicy) CallPathPolicy {
	if policy.MaxDepth <= 0 {
		policy.MaxDepth = 8
	}
	if policy.MaxPaths <= 0 {
		policy.MaxPaths = 8
	}
	if policy.ScanBudget <= 0 {
		policy.ScanBudget = 10000
	}
	return policy
}

func (t *CallPathTracer) node(ctx context.Context, id string) (*basetypes.Node, error) {
	if t.contextReader != nil {
		return t.contextReader.GetNodeContext(ctx, id)
	}
	if reader, ok := t.reader.(graph_store.ContextReader); ok {
		return reader.GetNodeContext(ctx, id)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return t.reader.GetNode(id), nil
}

func (t *CallPathTracer) edges(ctx context.Context, id string, reverse bool) ([]*basetypes.Edge, error) {
	if t.contextReader != nil {
		if reverse {
			return t.contextReader.GetInEdgesContext(ctx, id)
		}
		return t.contextReader.GetOutEdgesContext(ctx, id)
	}
	if reader, ok := t.reader.(graph_store.ContextReader); ok {
		if reverse {
			return reader.GetInEdgesContext(ctx, id)
		}
		return reader.GetOutEdgesContext(ctx, id)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if reverse {
		return t.reader.GetInEdges(id), nil
	}
	return t.reader.GetOutEdges(id), nil
}

func (t *CallPathTracer) bidirectional(ctx context.Context, sourceID, targetID string, policy CallPathPolicy, result *CallPathResult, addGap func(CallPathGap)) (int, map[string]int, map[string]int, map[string][]*basetypes.Edge, map[string][]*basetypes.Edge, error) {
	forward := map[string]int{sourceID: 0}
	reverse := map[string]int{targetID: 0}
	forwardParents := make(map[string][]*basetypes.Edge)
	reverseNext := make(map[string][]*basetypes.Edge)
	fFrontier := []string{sourceID}
	rFrontier := []string{targetID}
	fDepth, rDepth := 0, 0
	best := -1

	for len(fFrontier) > 0 && len(rFrontier) > 0 {
		if len(fFrontier) < len(rFrontier) || (len(fFrontier) == len(rFrontier) && fDepth <= rDepth) {
			next, depth, err := t.expandLayer(ctx, fFrontier, fDepth, false, forward, forwardParents, policy, result, addGap)
			if err != nil {
				return best, forward, reverse, forwardParents, reverseNext, err
			}
			fFrontier, fDepth = next, depth
		} else {
			next, depth, err := t.expandLayer(ctx, rFrontier, rDepth, true, reverse, reverseNext, policy, result, addGap)
			if err != nil {
				return best, forward, reverse, forwardParents, reverseNext, err
			}
			rFrontier, rDepth = next, depth
		}
		for id, left := range forward {
			if right, ok := reverse[id]; ok {
				candidate := left + right
				if candidate <= policy.MaxDepth && (best < 0 || candidate < best) {
					best = candidate
				}
			}
		}
		if result.Truncated || (best >= 0 && fDepth+rDepth >= best) {
			break
		}
	}
	if len(fFrontier) == 0 || len(rFrontier) == 0 {
		return best, forward, reverse, forwardParents, reverseNext, nil
	}
	return best, forward, reverse, forwardParents, reverseNext, nil
}

func (t *CallPathTracer) expandLayer(ctx context.Context, frontier []string, depth int, reverseDirection bool, distances map[string]int, parents map[string][]*basetypes.Edge, policy CallPathPolicy, result *CallPathResult, addGap func(CallPathGap)) ([]string, int, error) {
	if depth >= policy.MaxDepth {
		for _, id := range frontier {
			edges, err := t.edges(ctx, id, reverseDirection)
			if err != nil {
				return nil, depth, err
			}
			for _, edge := range sortedCallEdges(edges) {
				if !t.consumeEdge(edge, policy, result) {
					return nil, depth, nil
				}
				if isCallEdge(edge) {
					addGap(CallPathGap{Code: "max_depth", From: edge.From, To: edge.To, Kind: edge.Kind, Origin: edge.Origin, Tier: edge.ResolutionTier(), Via: edge.Via, Truncated: true, LowerBound: policy.MaxDepth + 1})
				}
			}
		}
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "max_depth")
		return nil, depth, nil
	}
	next := make([]string, 0)
	for _, id := range frontier {
		edges, err := t.edges(ctx, id, reverseDirection)
		if err != nil {
			return nil, depth, err
		}
		hasCall := false
		for _, edge := range sortedCallEdges(edges) {
			if !t.consumeEdge(edge, policy, result) {
				return nil, depth, nil
			}
			if edge == nil || edge.Kind != basetypes.EdgeCalls {
				if edge != nil {
					addGap(CallPathGap{Code: "filtered_edge", From: edge.From, To: edge.To, Kind: edge.Kind, Origin: edge.Origin, Tier: edge.ResolutionTier(), Via: edge.Via})
				}
				continue
			}
			hasCall = true
			nextID := edge.To
			if reverseDirection {
				nextID = edge.From
			}
			node, err := t.node(ctx, nextID)
			if err != nil {
				return nil, depth, err
			}
			if node == nil {
				addGap(CallPathGap{Code: "external_boundary", From: edge.From, To: edge.To, Kind: edge.Kind, Origin: edge.Origin, Tier: edge.ResolutionTier(), Via: edge.Via})
				continue
			}
			if _, ok := distances[nextID]; ok {
				if distances[nextID] == depth+1 {
					if reverseDirection {
						parents[nextID] = append(parents[nextID], edge)
					} else {
						parents[nextID] = append(parents[nextID], edge)
					}
				}
				continue
			}
			distances[nextID] = depth + 1
			result.Stats.VisitedStates++
			parents[nextID] = append(parents[nextID], edge)
			next = append(next, nextID)
		}
		if depth == 0 && !hasCall {
			code := "source_no_out_edges"
			if reverseDirection {
				code = "target_no_in_edges"
			}
			addGap(CallPathGap{Code: code, From: id, To: id})
		}
	}
	sort.Strings(next)
	return next, depth + 1, nil
}

func (t *CallPathTracer) consumeEdge(edge *basetypes.Edge, policy CallPathPolicy, result *CallPathResult) bool {
	// ScannedEdges and ScanBudget describe traversal work, not unrelated
	// adjacency rows such as file-defines edges. Those rows remain available as
	// filtered Gap evidence without consuming the call-path budget.
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return true
	}
	if result.Stats.TraversedEdges >= policy.ScanBudget {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "scan_budget")
		if edge != nil {
			result.Gaps = append(result.Gaps, CallPathGap{Code: "scan_budget", From: edge.From, To: edge.To, Kind: edge.Kind, Truncated: true})
		}
		return false
	}
	result.Stats.TraversedEdges++
	return true
}

func isCallEdge(edge *basetypes.Edge) bool { return edge != nil && edge.Kind == basetypes.EdgeCalls }

func sortedCallEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	out := append([]*basetypes.Edge(nil), edges...)
	sort.SliceStable(out, func(i, j int) bool {
		return edgeSortKey(out[i]) < edgeSortKey(out[j])
	})
	return out
}

func edgeSortKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile
}

func enumerateShortestPaths(sourceID, targetID string, best int, forward, reverse map[string]int, forwardParents, reverseNext map[string][]*basetypes.Edge, maxPaths int) []CallPath {
	if best == 0 {
		return []CallPath{{Nodes: []string{sourceID}}}
	}
	meets := make([]string, 0)
	for id, left := range forward {
		if right, ok := reverse[id]; ok && left+right == best {
			meets = append(meets, id)
		}
	}
	if len(meets) == 0 {
		return nil
	}
	sort.Strings(meets)
	left := make([]CallPath, 0, maxPaths)
	var buildLeft func(string, []string, []*basetypes.Edge)
	buildLeft = func(id string, nodes []string, edges []*basetypes.Edge) {
		if len(left) >= maxPaths {
			return
		}
		if id == sourceID {
			reversedNodes := append([]string(nil), nodes...)
			reversedEdges := append([]*basetypes.Edge(nil), edges...)
			for i, j := 0, len(reversedNodes)-1; i < j; i, j = i+1, j-1 {
				reversedNodes[i], reversedNodes[j] = reversedNodes[j], reversedNodes[i]
			}
			for i, j := 0, len(reversedEdges)-1; i < j; i, j = i+1, j-1 {
				reversedEdges[i], reversedEdges[j] = reversedEdges[j], reversedEdges[i]
			}
			left = append(left, CallPath{Nodes: reversedNodes, Edges: reversedEdges})
			return
		}
		parents := append([]*basetypes.Edge(nil), forwardParents[id]...)
		sort.SliceStable(parents, func(i, j int) bool { return edgeSortKey(parents[i]) < edgeSortKey(parents[j]) })
		for _, edge := range parents {
			if edge == nil || forward[edge.From]+1 != forward[id] || !shortestPrefix(forward, reverse, id, best) {
				continue
			}
			buildLeft(edge.From, append(nodes, edge.From), append(edges, edge))
		}
	}
	for _, meet := range meets {
		buildLeft(meet, []string{meet}, nil)
		if len(left) >= maxPaths {
			break
		}
	}

	paths := make([]CallPath, 0, maxPaths)
	for _, base := range left {
		var buildRight func(string, []string, []*basetypes.Edge)
		buildRight = func(id string, nodes []string, edges []*basetypes.Edge) {
			if len(paths) >= maxPaths {
				return
			}
			if id == targetID {
				paths = append(paths, CallPath{Nodes: append([]string(nil), nodes...), Edges: append([]*basetypes.Edge(nil), edges...)})
				return
			}
			nextEdges := append([]*basetypes.Edge(nil), reverseNext[id]...)
			sort.SliceStable(nextEdges, func(i, j int) bool { return edgeSortKey(nextEdges[i]) < edgeSortKey(nextEdges[j]) })
			for _, edge := range nextEdges {
				if edge == nil || reverse[edge.To]+1 != reverse[id] || !shortestSuffix(forward, reverse, id, best) {
					continue
				}
				buildRight(edge.To, append(nodes, edge.To), append(edges, edge))
			}
		}
		buildRight(base.Nodes[len(base.Nodes)-1], base.Nodes, base.Edges)
	}
	return paths
}

func shortestPrefix(forward, reverse map[string]int, id string, best int) bool {
	left, ok := forward[id]
	if !ok || left > best {
		return false
	}
	if right, exists := reverse[id]; exists {
		return left+right == best
	}
	// A one-sided search may reach the target before the reverse frontier has
	// expanded. Such nodes are still valid shortest-path prefixes; the final
	// meet is the target itself.
	return id != "" && left <= best
}

func shortestSuffix(forward, reverse map[string]int, id string, best int) bool {
	right, ok := reverse[id]
	if !ok || right > best {
		return false
	}
	if left, exists := forward[id]; exists {
		return left+right == best
	}
	// The reverse frontier may contain the shortest suffix after the forward
	// search has already stopped. Continue following that suffix to the target.
	return id != "" && right <= best
}

func hasTruncationGap(gaps []CallPathGap) bool {
	for _, gap := range gaps {
		if gap.Truncated {
			return true
		}
	}
	return false
}

func appendCallPathUnique(items []string, value string) []string {
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}
