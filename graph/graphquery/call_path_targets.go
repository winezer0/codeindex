package graphquery

import (
	"context"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// MultiTargetCallPathResult contains paths to all reachable targets from one source.
// The traversal owns one shared budget and preserves unresolved boundaries once.
type MultiTargetCallPathResult struct {
	Paths          map[string][]CallPath
	PotentialPaths []PotentialPath
	Gaps           []CallPathGap
	Stats          QueryStats
	Truncated      bool
}

type multiTargetCallPathState struct {
	node  string
	path  CallPath
	depth int
}

// TraceToTargets performs one bounded forward traversal for multiple targets.
// It is intended for sink discovery where running Trace once per target would
// repeatedly scan the same caller-side graph prefix.
func (t *CallPathTracer) TraceToTargets(ctx context.Context, sourceID string, targetIDs []string, policy CallPathPolicy) (MultiTargetCallPathResult, error) {
	result := MultiTargetCallPathResult{Paths: make(map[string][]CallPath)}
	if t == nil || t.view == nil {
		return result, nil
	}
	if t.view.ContextReader() == nil {
		return result, graph_store.ErrContextReaderUnavailable
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	policy = normalizeCallPathPolicy(policy)
	targetSet := make(map[string]struct{}, len(targetIDs))
	for _, targetID := range targetIDs {
		if targetID != "" {
			targetSet[targetID] = struct{}{}
		}
	}
	if sourceID == "" {
		return result, nil
	}

	seenGaps := make(map[string]struct{})
	addGap := func(gap CallPathGap) {
		key := gapKey(gap)
		if _, exists := seenGaps[key]; exists {
			return
		}
		seenGaps[key] = struct{}{}
		result.Gaps = append(result.Gaps, gap)
	}
	seenStates := map[string]struct{}{multiTargetStateKey(sourceID, StateConfirmed): {}}
	queue := []multiTargetCallPathState{{node: sourceID, path: CallPath{Nodes: []string{sourceID}, Confidence: 1, State: StateConfirmed}}}
	result.Stats.VisitedStates = 1
	potentialSeen := make(map[string]struct{})
	stop := false

	for len(queue) > 0 && !stop {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		state := queue[0]
		queue = queue[1:]
		if _, target := targetSet[state.node]; target {
			if len(result.Paths[state.node]) < policy.MaxPaths {
				result.Paths[state.node] = append(result.Paths[state.node], state.path)
			}
		}
		if state.depth >= policy.MaxDepth {
			result.Truncated = true
			result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "max_depth")
			addGap(CallPathGap{Code: "max_depth", From: state.node, BreakpointNodeID: state.node, Truncated: true, LowerBound: intPointer(state.depth + 1)})
			continue
		}

		edgesByNode, err := t.edgesBatch(ctx, []string{state.node}, false, policy)
		if err != nil {
			return result, err
		}
		for _, edge := range sortedCallEdges(edgesByNode[state.node]) {
			if !consumeMultiTargetEdge(edge, policy, &result, state.node, state.depth+1, addGap) {
				stop = true
				break
			}
			if !traversalAllowed(edge, policy) {
				addGap(filteredGap(edge, state.node, "", false, policy))
				continue
			}
			if repoutils.IsUnresolvedTarget(edge.To) {
				gap := dynamicGap(edge, state.node, "", false, "unresolved_symbol", policy)
				addGap(gap)
				if key := multiTargetBoundaryKey(state.node, edge); key != "" {
					if _, seen := potentialSeen[key]; !seen {
						potentialSeen[key] = struct{}{}
						result.PotentialPaths = append(result.PotentialPaths, PotentialPath{
							PrefixNodes:  append([]string(nil), state.path.Nodes...),
							PrefixEdges:  append([]*basetypes.Edge(nil), state.path.Edges...),
							BoundaryEdge: edge, BoundaryRef: edgeRefOf(edge),
							Status:            multiTargetBoundaryStatus(edge),
							Confidence:        potentialPathConfidence(state.path.Edges, edge),
							ResolverReason:    resolverReason(edge),
							CandidateEvidence: append([]basetypes.CandidateEvidence(nil), candidateEvidence(edge)...),
						})
					}
				}
				candidates, candidateTruncated, candidateErr := t.candidateCallPathEdges(ctx, edge, false, policy)
				if candidateErr != nil {
					return result, candidateErr
				}
				if candidateTruncated {
					result.Truncated = true
					result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "candidate_budget")
					addGap(CallPathGap{Code: "candidate_budget", From: edge.From, To: edge.To, BreakpointNodeID: state.node, CandidateNodeIDs: CandidateNodeIDsFromEdge(edge), CandidateEvidence: CandidateEvidenceFromEdge(edge), BoundaryEdge: edge, Confidence: CallPathBoundaryConfidence(edge), Truncated: true, LowerBound: intPointer(state.depth + 1)})
				}
				result.Stats.CandidateBranches += len(candidates)
				for _, candidate := range candidates {
					if !t.enqueueMultiTargetState(ctx, &queue, seenStates, state, candidate, policy, &result, addGap) {
						stop = true
						break
					}
				}
				continue
			}
			if !t.enqueueMultiTargetState(ctx, &queue, seenStates, state, edge, policy, &result, addGap) {
				stop = true
				break
			}
		}
	}
	if len(queue) > 0 {
		result.Truncated = true
	}
	return result, nil
}

func (t *CallPathTracer) enqueueMultiTargetState(ctx context.Context, queue *[]multiTargetCallPathState, seen map[string]struct{}, state multiTargetCallPathState, edge *basetypes.Edge, policy CallPathPolicy, result *MultiTargetCallPathResult, addGap func(CallPathGap)) bool {
	if edge == nil || edge.To == "" {
		return true
	}
	nodes, err := t.nodesByIDs(ctx, []string{edge.To})
	if err != nil {
		result.Truncated = true
		return false
	}
	if nodes[edge.To] == nil {
		addGap(CallPathGap{Code: "external_boundary", From: edge.From, To: edge.To, BreakpointNodeID: state.node, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), EvidenceEdges: evidenceEdges(edge, policy), Confidence: callPathBoundaryConfidence(edge)})
		return true
	}
	nextPath := extendMultiTargetPath(state.path, edge)
	key := multiTargetStateKey(edge.To, nextPath.State)
	if _, exists := seen[key]; exists {
		return true
	}
	if result.Stats.VisitedStates >= policy.MaxStates {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "max_states")
		addGap(CallPathGap{Code: "max_states", From: edge.From, To: edge.To, BreakpointNodeID: state.node, Kind: edge.Kind, Origin: edge.Origin, Confidence: callPathEdgeConfidence(edge), Truncated: true, LowerBound: intPointer(state.depth + 1)})
		return false
	}
	seen[key] = struct{}{}
	result.Stats.VisitedStates++
	*queue = append(*queue, multiTargetCallPathState{node: edge.To, path: nextPath, depth: state.depth + 1})
	return true
}

func extendMultiTargetPath(path CallPath, edge *basetypes.Edge) CallPath {
	next := CallPath{
		Nodes:            append([]string(nil), path.Nodes...),
		Edges:            append([]*basetypes.Edge(nil), path.Edges...),
		RelationContexts: append([]RelationContext(nil), path.RelationContexts...),
		Confidence:       path.Confidence,
		State:            path.State,
	}
	next.Nodes = append(next.Nodes, edge.To)
	next.Edges = append(next.Edges, edge)
	next.RelationContexts = append(next.RelationContexts, relationContext(edge))
	next.Confidence = minCallPathConfidenceValue(path.Confidence, callPathEdgeConfidence(edge))
	next.State = callPathState(next.Edges)
	return next
}

func minCallPathConfidenceValue(left, right float64) float64 {
	if left <= 0 {
		return right
	}
	if right <= 0 || right < left {
		return right
	}
	return left
}

func consumeMultiTargetEdge(edge *basetypes.Edge, policy CallPathPolicy, result *MultiTargetCallPathResult, breakpoint string, lowerBound int, addGap func(CallPathGap)) bool {
	if edge == nil {
		return true
	}
	if result.Stats.TraversedEdges >= policy.ScanBudget {
		result.Truncated = true
		result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "scan_budget")
		addGap(CallPathGap{Code: "scan_budget", From: edge.From, To: edge.To, BreakpointNodeID: breakpoint, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), EvidenceEdges: evidenceEdges(edge, policy), Confidence: callPathEdgeConfidence(edge), Truncated: true, LowerBound: intPointer(lowerBound)})
		return false
	}
	result.Stats.TraversedEdges++
	return true
}

func multiTargetStateKey(node string, state ResolutionState) string {
	return node + "\x00" + string(state)
}

func multiTargetBoundaryKey(node string, edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return node + "\x00" + edgeRefOf(edge).From + "\x00" + edgeRefOf(edge).To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line)
}

func multiTargetBoundaryStatus(edge *basetypes.Edge) string {
	if len(candidateEvidence(edge)) > 0 {
		return "potential"
	}
	return "unresolved"
}
