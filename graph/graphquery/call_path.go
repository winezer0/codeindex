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
	Budget                   Budget
	Profile                  basetypes.FlowProfile
	AllowedKinds             []basetypes.EdgeKind
	AllowedLayers            []basetypes.RelationLayer
	IncludeRouteHandlers     bool
	IncludeMethodDispatch    bool
	IncludeDynamicCandidates bool
	Confidence               ConfidenceFilter
	IncludeEvidenceEdges     bool
}

// CallPath is an ordered source-to-target path with per-hop edge evidence.
type CallPath struct {
	Nodes            []string
	Edges            []*basetypes.Edge
	RelationContexts []RelationContext
	Confidence       float64
	State            ResolutionState
}

// CallPathGap records incomplete reachability evidence without claiming that
// the target is unreachable or that a finding is safe.
type CallPathGap struct {
	Code              string
	From              string
	To                string
	BreakpointNodeID  string
	TargetNodeID      string
	Kind              basetypes.EdgeKind
	Origin            string
	Vias              []string
	DispatchReason    string
	EvidenceEdges     []*basetypes.Edge
	CandidateNodeIDs  []string
	CandidateEvidence []basetypes.CandidateEvidence
	BoundaryEdge      *basetypes.Edge
	Confidence        float64
	Truncated         bool
	LowerBound        *int
}

// EdgeRef identifies a persisted edge without treating its target as a node.
// It is especially important for unresolved boundaries, whose target is not
// allowed to enter the confirmed node sequence.
type EdgeRef struct {
	From     string
	To       string
	Kind     basetypes.EdgeKind
	FilePath string
	Line     int
	ArgCount string
	Alias    string
}

// PotentialPath preserves a confirmed prefix and an unresolved call boundary.
// The boundary is evidence, not a confirmed path hop.
type PotentialPath struct {
	PrefixNodes       []string
	PrefixEdges       []*basetypes.Edge
	BoundaryEdge      *basetypes.Edge
	BoundaryRef       EdgeRef
	Status            string
	Confidence        float64
	ResolverReason    string
	CandidateEvidence []basetypes.CandidateEvidence
}

// CallPathResult is the backend-neutral result of a bounded call-path query.
type CallPathResult struct {
	Paths          []CallPath
	PotentialPaths []PotentialPath
	Gaps           []CallPathGap
	Stats          QueryStats
	Truncation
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

// NewDefaultCallPathTracer builds the canonical query engine and reuses its
// standard projections so callers cannot accidentally omit required projectors.
func NewDefaultCallPathTracer(ctx context.Context, reader graph_store.ContextQueryReader) (*CallPathTracer, error) {
	engine, err := NewContextQueryEngine(ctx, reader)
	if err != nil {
		return nil, err
	}
	return engine.CallPathTracer(), nil
}

// Trace performs a bounded bidirectional search and retains all shortest paths
// that fit the result bound.
func (t *CallPathTracer) Trace(ctx context.Context, sourceID, targetID string, policy CallPathPolicy) (result CallPathResult, err error) {
	defer func() { finalizeCallPathTruncation(&result) }()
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
		result.Paths = []CallPath{{Nodes: []string{sourceID}, Confidence: 1}}
		result.LowerBound = intPointer(0)
		return result, nil
	}
	best, forward, reverse, forwardParents, reverseNext, err := t.bidirectional(ctx, sourceID, targetID, policy, &result, addGap)
	if err != nil {
		return result, err
	}
	result.Stats.VisitedStates = distinctVisitedStates(forward, reverse)
	if best < 0 {
		result.PotentialPaths = potentialPathsFromGaps(sourceID, result.Gaps, forwardParents, forward)
		if !result.Truncated {
			addGap(CallPathGap{Code: "no_path_within_bounds", From: sourceID, To: targetID, BreakpointNodeID: sourceID})
		}
		return result, nil
	}
	result.LowerBound = intPointer(best)
	result.Paths = enumerateShortestPaths(sourceID, targetID, best, forward, reverse, forwardParents, reverseNext, policy.Budget.MaxPaths)
	for i := range result.Paths {
		result.Paths[i].Confidence = callPathConfidence(result.Paths[i].Edges)
		result.Paths[i].State = callPathState(result.Paths[i].Edges)
	}
	if len(result.Paths) >= policy.Budget.MaxPaths {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "result_limit")
		addGap(CallPathGap{Code: "result_limit", From: sourceID, To: targetID, BreakpointNodeID: sourceID, Truncated: true, LowerBound: intPointer(best)})
	}
	result.PotentialPaths = potentialPathsFromGaps(sourceID, result.Gaps, forwardParents, forward)
	return result, nil
}

// finalizeCallPathTruncation attaches complete bounded-query diagnostics.
func finalizeCallPathTruncation(result *CallPathResult) {
	if result == nil {
		return
	}
	result.Truncation.Reasons = append([]string(nil), result.Stats.TruncationReasons...)
	result.Truncation.ScannedNodes = result.Stats.VisitedStates
	result.Truncation.ScannedEdges = result.Stats.TraversedEdges
	for _, path := range result.Paths {
		if len(path.Edges) > result.Truncation.Depth {
			result.Truncation.Depth = len(path.Edges)
		}
	}
}
func callPathState(edges []*basetypes.Edge) ResolutionState {
	state := StateResolved
	for _, edge := range edges {
		edgeState := ResolutionStateOf(edge)
		if edgeState == StateCandidate {
			return StateCandidate
		}
		if edgeState == StateUnresolved {
			state = StateUnresolved
		}
	}
	return state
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
		policy.IncludeRouteHandlers = true
		policy.IncludeMethodDispatch = true
	}
	if policy.Budget.MaxDepth <= 0 {
		policy.Budget.MaxDepth = 8
	}
	if policy.Budget.MaxPaths <= 0 {
		policy.Budget.MaxPaths = 8
	}
	if policy.Budget.MaxEdges <= 0 {
		policy.Budget.MaxEdges = 10000
	}
	if policy.Budget.MaxStates <= 0 {
		policy.Budget.MaxStates = 10000
	}
	if policy.Budget.MaxCandidates <= 0 {
		policy.Budget.MaxCandidates = 8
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
				if candidate <= policy.Budget.MaxDepth && (best < 0 || candidate < best) {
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
	if result.Stats.TraversedEdges >= policy.Budget.MaxEdges {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "scan_budget")
		addGap(CallPathGap{Code: "scan_budget", From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, TargetNodeID: target, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), EvidenceEdges: evidenceEdges(edge, policy), Confidence: callPathEdgeConfidence(edge), Truncated: true, LowerBound: intPointer(lowerBound)})
		return false
	}
	result.Stats.TraversedEdges++
	return true
}
func traversalAllowed(edge *basetypes.Edge, policy CallPathPolicy) bool {
	if edge == nil {
		return false
	}
	if !ConfidenceAllows(edge, policy.Confidence) && !candidateCarrierAllowed(edge, policy) {
		return false
	}
	if len(policy.AllowedLayers) > 0 {
		allowed := false
		descriptor, _ := basetypes.DescribeRelation(edge.Kind)
		for _, layer := range policy.AllowedLayers {
			if descriptor.Layer == layer {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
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
	return (policy.IncludeRouteHandlers && edge.Kind == basetypes.EdgeRouteToHandler) ||
		(policy.IncludeMethodDispatch && edge.Kind == basetypes.EdgeMethodDispatchTo)
}
func candidateCarrierAllowed(edge *basetypes.Edge, policy CallPathPolicy) bool {
	if !callCandidateExpansionEnabled(policy) || !basetypes.IsUnresolvedTarget(edge.To) || len(CandidateNodeIDsFromEdge(edge)) == 0 {
		return false
	}
	return ConfidenceAllows(edge, ConfidenceFilter{Origins: policy.Confidence.Origins})
}
func filteredGap(edge *basetypes.Edge, breakpoint, target string, reverse bool, policy CallPathPolicy) CallPathGap {
	code, reason := "filtered_edge", ""
	if !ConfidenceAllows(edge, policy.Confidence) {
		code = "low_confidence_filtered"
	}
	if code == "filtered_edge" && isDynamicDispatchEvidence(edge.Kind) {
		code, reason = "dynamic_dispatch_boundary", dynamicDispatchReason(edge.Kind)
	}
	return CallPathGap{Code: code, From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, TargetNodeID: target, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), DispatchReason: reason, EvidenceEdges: evidenceEdges(edge, policy), CandidateNodeIDs: candidateNodeIDs(edge, reverse), Confidence: callPathEdgeConfidence(edge)}
}
func dynamicGap(edge *basetypes.Edge, breakpoint, target string, reverse bool, reason string, policy CallPathPolicy) CallPathGap {
	confidence := callPathEdgeConfidence(edge)
	if reason == "unresolved_symbol" {
		confidence = callPathBoundaryConfidence(edge)
	}
	return CallPathGap{Code: "dynamic_dispatch_boundary", From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, TargetNodeID: target, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), DispatchReason: reason, EvidenceEdges: evidenceEdges(edge, policy), CandidateNodeIDs: candidateNodeIDs(edge, reverse), CandidateEvidence: candidateEvidence(edge), BoundaryEdge: edge, Confidence: confidence}
}
func isDynamicDispatchEvidence(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeReferences || kind == basetypes.EdgeMatches || kind == basetypes.EdgeMethodDispatchTo || kind == basetypes.EdgeImplements
}
func dynamicDispatchReason(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeMethodDispatchTo, basetypes.EdgeImplements:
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
	if evidence := candidateEvidence(edge); len(evidence) > 0 {
		ids := make([]string, 0, len(evidence))
		seen := make(map[string]struct{}, len(evidence))
		for _, item := range evidence {
			if item.CandidateID == "" {
				continue
			}
			if _, ok := seen[item.CandidateID]; ok {
				continue
			}
			seen[item.CandidateID] = struct{}{}
			ids = append(ids, item.CandidateID)
		}
		if len(ids) > 0 {
			return ids
		}
	}
	if ids := candidateIDsFromMeta(edge); len(ids) > 0 {
		return ids
	}
	if reverse {
		return []string{edge.From}
	}
	return []string{edge.To}
}
func candidateEvidence(edge *basetypes.Edge) []basetypes.CandidateEvidence {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	value := edge.Meta[basetypes.MetaCandidateEvidence]
	switch typed := value.(type) {
	case []basetypes.CandidateEvidence:
		return append([]basetypes.CandidateEvidence(nil), typed...)
	case []any:
		out := make([]basetypes.CandidateEvidence, 0, len(typed))
		for _, item := range typed {
			if evidence, ok := decodeCandidateEvidence(item); ok {
				out = append(out, evidence)
			}
		}
		return out
	case []map[string]any:
		out := make([]basetypes.CandidateEvidence, 0, len(typed))
		for _, item := range typed {
			if evidence, ok := decodeCandidateEvidence(item); ok {
				out = append(out, evidence)
			}
		}
		return out
	default:
		return nil
	}
}

// CandidateEvidenceFromEdge reads structured resolver candidates from an edge
// in both in-memory and JSON-decoded metadata representations.
func CandidateEvidenceFromEdge(edge *basetypes.Edge) []basetypes.CandidateEvidence {
	return candidateEvidence(edge)
}

// CandidateNodeIDsFromEdge returns stable candidate node IDs from structured
// evidence or its persisted ID projection, falling back to the edge endpoint.
func CandidateNodeIDsFromEdge(edge *basetypes.Edge) []string {
	return candidateNodeIDs(edge, false)
}

// ExplicitCandidateNodeIDsFromEdge returns only candidate IDs persisted as
// resolver evidence. It deliberately does not fall back to an unresolved edge
// endpoint, because that endpoint is a boundary rather than a candidate.
func ExplicitCandidateNodeIDsFromEdge(edge *basetypes.Edge) []string {
	if edge == nil {
		return nil
	}
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	if evidence := candidateEvidence(edge); len(evidence) > 0 {
		for _, item := range evidence {
			if item.CandidateID == "" {
				continue
			}
			if _, ok := seen[item.CandidateID]; ok {
				continue
			}
			seen[item.CandidateID] = struct{}{}
			ids = append(ids, item.CandidateID)
		}
	}
	for _, id := range candidateIDsFromMeta(edge) {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}
func decodeCandidateEvidence(value any) (basetypes.CandidateEvidence, bool) {
	mapValue, ok := value.(map[string]any)
	if !ok {
		return basetypes.CandidateEvidence{}, false
	}
	result := basetypes.CandidateEvidence{}
	if value, ok := mapValue["candidate_id"].(string); ok {
		result.CandidateID = value
	}
	if value, ok := mapValue["match_type"].(string); ok {
		result.MatchType = value
	}
	if value, ok := mapValue["reason"].(string); ok {
		result.Reason = value
	}
	if value, ok := mapValue["import_path"].(string); ok {
		result.ImportPath = value
	}
	if value, ok := mapValue["imported_name"].(string); ok {
		result.ImportedName = value
	}
	return result, result.CandidateID != ""
}
func candidateIDsFromMeta(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	switch typed := edge.Meta[basetypes.MetaCandidateIDs].(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		ids := make([]string, 0, len(typed))
		for _, item := range typed {
			if id, ok := item.(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
		return ids
	default:
		return nil
	}
}
func potentialPathsFromGaps(sourceID string, gaps []CallPathGap, parents map[string][]*basetypes.Edge, distances map[string]int) []PotentialPath {
	paths := make([]PotentialPath, 0)
	for _, gap := range gaps {
		if gap.BoundaryEdge == nil || gap.Code != "dynamic_dispatch_boundary" || gap.DispatchReason != "unresolved_symbol" {
			continue
		}
		nodes, edges, ok := prefixFromParents(sourceID, gap.BreakpointNodeID, parents, distances)
		if !ok {
			continue
		}
		paths = append(paths, PotentialPath{
			PrefixNodes: nodes, PrefixEdges: edges, BoundaryEdge: gap.BoundaryEdge,
			BoundaryRef: edgeRefOf(gap.BoundaryEdge), Status: string(StateUnresolved),
			Confidence:     potentialPathConfidence(edges, gap.BoundaryEdge),
			ResolverReason: resolverReason(gap.BoundaryEdge), CandidateEvidence: append([]basetypes.CandidateEvidence(nil), gap.CandidateEvidence...),
		})
	}
	return paths
}
func prefixFromParents(sourceID, breakpoint string, parents map[string][]*basetypes.Edge, distances map[string]int) ([]string, []*basetypes.Edge, bool) {
	if breakpoint == sourceID {
		return []string{sourceID}, nil, true
	}
	if _, ok := distances[breakpoint]; !ok {
		return nil, nil, false
	}
	nodes := []string{breakpoint}
	edges := make([]*basetypes.Edge, 0, distances[breakpoint])
	current := breakpoint
	for current != sourceID {
		candidates := parents[current]
		if len(candidates) == 0 {
			return nil, nil, false
		}
		edge := candidates[0]
		edges = append([]*basetypes.Edge{edge}, edges...)
		nodes = append([]string{edge.From}, nodes...)
		current = edge.From
	}
	return nodes, edges, true
}
func potentialPathConfidence(prefix []*basetypes.Edge, boundary *basetypes.Edge) float64 {
	confidence := callPathConfidence(prefix)
	boundaryConfidence := CallPathBoundaryConfidence(boundary)
	if confidence <= 0 || boundaryConfidence < confidence {
		return boundaryConfidence
	}
	return confidence
}
func resolverReason(edge *basetypes.Edge) string {
	if edge != nil && edge.Meta != nil {
		if reason, ok := edge.Meta[basetypes.MetaResolverReason].(string); ok {
			return reason
		}
	}
	return "unresolved_symbol"
}
func edgeRefOf(edge *basetypes.Edge) EdgeRef {
	if edge == nil {
		return EdgeRef{}
	}
	return EdgeRef{From: edge.From, To: edge.To, Kind: edge.Kind, FilePath: edge.SourceFile, Line: edge.Line, ArgCount: edgeArgCount(edge), Alias: edge.Alias}
}
func edgeArgCount(edge *basetypes.Edge) string {
	if edge == nil || edge.ArgCount == nil {
		return ""
	}
	return edge.ArgCount.String()
}
func evidenceEdges(edge *basetypes.Edge, policy CallPathPolicy) []*basetypes.Edge {
	if !policy.IncludeEvidenceEdges || edge == nil {
		return nil
	}
	return []*basetypes.Edge{edge}
}
func gapKey(gap CallPathGap) string {
	return gap.Code + "\x00" + gap.From + "\x00" + gap.To + "\x00" + string(gap.Kind) + "\x00" + gap.Origin + "\x00" + gap.DispatchReason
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
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" + edge.Origin
}
