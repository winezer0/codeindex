package graphquery

import (
	"context"
	"sort"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CallPathPolicy defines traversal edges, projection flags, evidence policy,
// and the shared bounds for one call-path query.
type CallPathPolicy struct {
	Profile              basetypes.FlowProfile
	AllowedKinds         []basetypes.EdgeKind
	IncludeRoutes        bool
	IncludeDispatch      bool
	MinTier              string
	IncludeEvidenceEdges bool
	MaxDepth             int
	MaxPaths             int
	ScanBudget           int
}

// CallPath is an ordered source-to-target path with per-hop edge evidence.
type CallPath struct {
	Nodes []string
	Edges []*basetypes.Edge
}

// CallPathGap records incomplete reachability evidence without claiming that
// the target is unreachable or that a finding is safe.
type CallPathGap struct {
	Code             string
	From             string
	To               string
	BreakpointNodeID string
	TargetNodeID     string
	Kind             basetypes.EdgeKind
	Origin           string
	Tier             string
	Via              string
	DispatchReason   string
	EvidenceEdges    []*basetypes.Edge
	CandidateNodeIDs []string
	Truncated        bool
	LowerBound       *int
}

// CallPathResult is the backend-neutral result of a bounded call-path query.
type CallPathResult struct {
	Paths      []CallPath
	Gaps       []CallPathGap
	Stats      QueryStats
	Truncated  bool
	LowerBound *int
}

// CallPathTracer performs bounded bidirectional traversal over one GraphView.
type CallPathTracer struct {
	view *GraphView
}

// newCallPathTracer creates a tracer over an explicitly configured graph view.
func newCallPathTracer(view *GraphView) *CallPathTracer {
	return &CallPathTracer{view: view}
}

// NewCallPathQuery creates the bounded call-path query service over an
// explicitly configured graph view.
func NewCallPathQuery(view *GraphView) *CallPathTracer {
	return newCallPathTracer(view)
}

// NewDefaultCallPathTracer creates only the projectors enabled by policy.
func NewDefaultCallPathTracer(ctx context.Context, reader graph_store.ContextQueryReader, policy CallPathPolicy) (*CallPathTracer, error) {
	var projectors []ContextProjector
	if policy.IncludeRoutes {
		projectors = append(projectors, NewContextRouteProjector(reader))
	}
	if policy.IncludeDispatch {
		dispatch, err := NewContextDispatchProjector(ctx, reader)
		if err != nil {
			return nil, err
		}
		projectors = append(projectors, dispatch)
	}
	projectors = append(projectors, NewContextDerivedProjector(reader))
	return newCallPathTracer(NewContextGraphView(reader, projectors...)), nil
}

// Trace performs a bounded bidirectional search and retains all shortest paths
// that fit the result bound.
func (t *CallPathTracer) Trace(ctx context.Context, sourceID, targetID string, policy CallPathPolicy) (CallPathResult, error) {
	result := CallPathResult{}
	if t == nil || t.view == nil {
		return result, nil
	}
	reader := t.view.ContextReader()
	if reader == nil {
		return result, graph_store.ErrContextReaderUnavailable
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	policy = normalizeCallPathPolicy(policy)
	seenGaps := make(map[string]struct{})
	addGap := func(g CallPathGap) {
		if g.BreakpointNodeID == "" {
			g.BreakpointNodeID = g.From
		}
		if g.TargetNodeID == "" {
			g.TargetNodeID = targetID
		}
		if g.From == "" {
			g.From = g.BreakpointNodeID
		}
		key := gapKey(g)
		if _, exists := seenGaps[key]; exists {
			return
		}
		seenGaps[key] = struct{}{}
		result.Gaps = append(result.Gaps, g)
	}

	source, err := reader.GetNodeContext(ctx, sourceID)
	if err != nil {
		return result, err
	}
	if source == nil {
		addGap(CallPathGap{Code: "source_not_found", From: sourceID, BreakpointNodeID: sourceID})
		return result, nil
	}
	target, err := reader.GetNodeContext(ctx, targetID)
	if err != nil {
		return result, err
	}
	if target == nil {
		addGap(CallPathGap{Code: "target_not_found", To: targetID, BreakpointNodeID: targetID})
		return result, nil
	}
	result.Stats.VisitedStates = 2
	if sourceID == targetID {
		result.Stats.VisitedStates = 1
		result.Paths = []CallPath{{Nodes: []string{sourceID}}}
		result.LowerBound = intPointer(0)
		return result, nil
	}

	best, forward, reverse, forwardParents, reverseNext, err := t.bidirectional(ctx, sourceID, targetID, policy, &result, addGap)
	if err != nil {
		return result, err
	}
	result.Stats.VisitedStates = distinctVisitedStates(forward, reverse)
	if best < 0 {
		if !result.Truncated {
			addGap(CallPathGap{Code: "no_path_within_bounds", From: sourceID, To: targetID, BreakpointNodeID: sourceID})
		}
		return result, nil
	}
	result.LowerBound = intPointer(best)
	result.Paths = enumerateShortestPaths(sourceID, targetID, best, forward, reverse, forwardParents, reverseNext, policy.MaxPaths)
	if len(result.Paths) >= policy.MaxPaths {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "result_limit")
		addGap(CallPathGap{Code: "result_limit", From: sourceID, To: targetID, BreakpointNodeID: sourceID, Truncated: true, LowerBound: intPointer(best)})
	}
	return result, nil
}

func distinctVisitedStates(forward, reverse map[string]int) int {
	seen := make(map[string]struct{}, len(forward)+len(reverse))
	for id := range forward {
		seen[id] = struct{}{}
	}
	for id := range reverse {
		seen[id] = struct{}{}
	}
	return len(seen)
}

func normalizeCallPathPolicy(policy CallPathPolicy) CallPathPolicy {
	if len(policy.AllowedKinds) == 0 && policy.Profile != "" {
		policy.AllowedKinds = basetypes.FlowKinds(policy.Profile)
	}
	if policy.Profile == basetypes.FlowCall {
		policy.IncludeRoutes = true
		policy.IncludeDispatch = true
	}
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

func (t *CallPathTracer) bidirectional(ctx context.Context, sourceID, targetID string, policy CallPathPolicy, result *CallPathResult, addGap func(CallPathGap)) (int, map[string]int, map[string]int, map[string][]*basetypes.Edge, map[string][]*basetypes.Edge, error) {
	forward := map[string]int{sourceID: 0}
	reverse := map[string]int{targetID: 0}
	forwardParents := make(map[string][]*basetypes.Edge)
	reverseNext := make(map[string][]*basetypes.Edge)
	fFrontier, rFrontier := []string{sourceID}, []string{targetID}
	fDepth, rDepth, best := 0, 0, -1
	fWork, rWork := len(fFrontier), len(rFrontier)

	for len(fFrontier) > 0 && len(rFrontier) > 0 {
		var next []string
		var depth int
		var work int
		var err error
		if fWork <= rWork {
			next, depth, work, err = t.expandLayer(ctx, fFrontier, fDepth, rDepth, false, sourceID, targetID, forward, forwardParents, policy, result, addGap)
			fFrontier, fDepth = next, depth
			if work > 0 {
				fWork = work
			}
		} else {
			next, depth, work, err = t.expandLayer(ctx, rFrontier, rDepth, fDepth, true, sourceID, targetID, reverse, reverseNext, policy, result, addGap)
			rFrontier, rDepth = next, depth
			if work > 0 {
				rWork = work
			}
		}
		if err != nil {
			return best, forward, reverse, forwardParents, reverseNext, err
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
	if best < 0 && !result.Truncated {
		if len(fFrontier) == 0 && len(rFrontier) > 0 {
			_, _, _, err := t.expandLayer(ctx, rFrontier, rDepth, fDepth, true, sourceID, targetID, reverse, reverseNext, policy, result, addGap)
			if err != nil {
				return best, forward, reverse, forwardParents, reverseNext, err
			}
		} else if len(rFrontier) == 0 && len(fFrontier) > 0 {
			_, _, _, err := t.expandLayer(ctx, fFrontier, fDepth, rDepth, false, sourceID, targetID, forward, forwardParents, policy, result, addGap)
			if err != nil {
				return best, forward, reverse, forwardParents, reverseNext, err
			}
		}
	}
	return best, forward, reverse, forwardParents, reverseNext, nil
}

func (t *CallPathTracer) consumeEdge(edge *basetypes.Edge, policy CallPathPolicy, result *CallPathResult, breakpoint, target string, lowerBound int, addGap func(CallPathGap)) bool {
	if edge == nil {
		return true
	}
	if result.Stats.TraversedEdges >= policy.ScanBudget {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "scan_budget")
		addGap(CallPathGap{Code: "scan_budget", From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, TargetNodeID: target, Kind: edge.Kind, Origin: edge.Origin, Tier: edge.ResolutionTier(), Via: edge.Via, EvidenceEdges: evidenceEdges(edge, policy), Truncated: true, LowerBound: intPointer(lowerBound)})
		return false
	}
	result.Stats.TraversedEdges++
	return true
}

func traversalAllowed(edge *basetypes.Edge, policy CallPathPolicy) bool {
	if edge == nil {
		return false
	}
	if policy.MinTier != "" && !meetsMinTier(edge.Origin, policy.MinTier) {
		return false
	}
	if len(policy.AllowedKinds) > 0 {
		for _, kind := range policy.AllowedKinds {
			if edge.Kind == kind {
				return true
			}
		}
		return false
	}
	if edge.Kind == basetypes.EdgeCalls {
		return true
	}
	return (policy.IncludeRoutes && edge.Kind == basetypes.EdgeRouteDispatches) ||
		(policy.IncludeDispatch && edge.Kind == basetypes.EdgeDispatchesTo)
}

func filteredGap(edge *basetypes.Edge, breakpoint, target string, reverse bool, policy CallPathPolicy) CallPathGap {
	code, reason := "filtered_edge", ""
	if policy.MinTier != "" && !meetsMinTier(edge.Origin, policy.MinTier) {
		code = "low_confidence_filtered"
	}
	if code == "filtered_edge" && isDispatchEvidence(edge.Kind) {
		code, reason = "dynamic_dispatch_boundary", dispatchReason(edge.Kind)
	}
	return CallPathGap{Code: code, From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, TargetNodeID: target, Kind: edge.Kind, Origin: edge.Origin, Tier: edge.ResolutionTier(), Via: edge.Via, DispatchReason: reason, EvidenceEdges: evidenceEdges(edge, policy), CandidateNodeIDs: candidateNodeIDs(edge, reverse)}
}

func dynamicGap(edge *basetypes.Edge, breakpoint, target string, reverse bool, reason string, policy CallPathPolicy) CallPathGap {
	return CallPathGap{Code: "dynamic_dispatch_boundary", From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, TargetNodeID: target, Kind: edge.Kind, Origin: edge.Origin, Tier: edge.ResolutionTier(), Via: edge.Via, DispatchReason: reason, EvidenceEdges: evidenceEdges(edge, policy), CandidateNodeIDs: candidateNodeIDs(edge, reverse)}
}

func isDispatchEvidence(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeReferences || kind == basetypes.EdgeMatches || kind == basetypes.EdgeDispatchesTo || kind == basetypes.EdgeImplements
}

func dispatchReason(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeDispatchesTo, basetypes.EdgeOverrides, basetypes.EdgeImplements:
		return "filtered_dispatch_edge"
	case basetypes.EdgeMatches:
		return "contract_candidate"
	default:
		return "reference_candidate"
	}
}

func candidateNodeIDs(edge *basetypes.Edge, reverse bool) []string {
	if edge == nil {
		return nil
	}
	if reverse {
		return []string{edge.From}
	}
	return []string{edge.To}
}

func evidenceEdges(edge *basetypes.Edge, policy CallPathPolicy) []*basetypes.Edge {
	if !policy.IncludeEvidenceEdges || edge == nil {
		return nil
	}
	return []*basetypes.Edge{edge}
}

func gapKey(gap CallPathGap) string {
	return gap.Code + "\x00" + gap.From + "\x00" + gap.To + "\x00" + string(gap.Kind) + "\x00" + gap.Origin + "\x00" + gap.Tier + "\x00" + gap.Via + "\x00" + gap.DispatchReason
}

func sortedCallEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	out := append([]*basetypes.Edge(nil), edges...)
	sort.SliceStable(out, func(i, j int) bool { return edgeSortKey(out[i]) < edgeSortKey(out[j]) })
	return out
}

func edgeSortKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" + edge.Origin + "\x00" + edge.ResolutionTier() + "\x00" + edge.Via
}
