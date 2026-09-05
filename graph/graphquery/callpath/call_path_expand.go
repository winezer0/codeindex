package callpath

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

func (t *Tracer) expandLayer(ctx context.Context, frontier []string, depth, oppositeDepth int, reverseDirection bool, sourceID, targetID string, distances map[string]int, parents map[string][]*basetypes.Edge, policy CallPathPolicy, result *CallPathResult, addGap func(CallPathGap)) ([]string, int, int, error) {
	next := make([]string, 0)
	pending := make([]callPathCandidate, 0)
	edgesByNode, err := t.edgesBatch(ctx, frontier, reverseDirection, policy)
	if err != nil {
		return nil, depth, 0, err
	}
	work := 0
	for _, id := range frontier {
		edges := sortedCallEdges(edgesByNode[id])
		work += len(edges)
		for _, edge := range edges {
			if !t.consumeEdge(edge, policy, result, id, targetID, depth+oppositeDepth, addGap) {
				return nil, depth, work, nil
			}
			if !traversalAllowed(edge, policy) {
				addGap(filteredGap(edge, id, targetID, reverseDirection, policy))
				continue
			}
			if depth >= policy.Budget.MaxDepth {
				addGap(CallPathGap{Code: "max_depth", From: edge.From, To: edge.To, BreakpointNodeID: id, TargetNodeID: targetID, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), Confidence: callPathEdgeConfidence(edge), Truncated: true, LowerBound: intPointer(policy.Budget.MaxDepth + 1)})
				result.Truncated = true
				result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "max_depth")
				continue
			}
			if repoutils.IsUnresolvedTarget(edge.To) {
				addGap(dynamicGap(edge, id, targetID, reverseDirection, "unresolved_symbol", policy))
				candidates, candidateTruncated, candidateErr := t.candidateCallPathEdges(ctx, edge, reverseDirection, policy)
				if candidateErr != nil {
					return nil, depth, work, candidateErr
				}
				if candidateTruncated {
					result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "candidate_budget")
					addGap(CallPathGap{Code: "candidate_budget", From: edge.From, To: edge.To, BreakpointNodeID: id, TargetNodeID: targetID, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), CandidateNodeIDs: traverse.CandidateNodeIDsFromEdge(edge), CandidateEvidence: traverse.CandidateEvidenceFromEdge(edge), BoundaryEdge: edge, Confidence: callPathBoundaryConfidence(edge), Truncated: true, LowerBound: intPointer(depth + 1)})
				}
				result.Stats.CandidateBranches += len(candidates)
				for _, candidate := range candidates {
					if !t.consumeEdge(candidate, policy, result, id, targetID, depth+oppositeDepth, addGap) {
						return nil, depth, work, nil
					}
					pending = append(pending, callPathCandidate{edge: candidate, nextID: candidate.To, breakpoint: id})
				}
				continue
			}
			nextID := edge.To
			if reverseDirection {
				nextID = edge.From
			}
			pending = append(pending, callPathCandidate{edge: edge, nextID: nextID, breakpoint: id})
		}
	}
	if len(pending) > 0 {
		ids := make([]string, 0, len(pending))
		seenIDs := make(map[string]struct{}, len(pending))
		for _, candidate := range pending {
			if _, seen := seenIDs[candidate.nextID]; seen {
				continue
			}
			seenIDs[candidate.nextID] = struct{}{}
			ids = append(ids, candidate.nextID)
		}
		nodes, nodeErr := t.nodesByIDs(ctx, ids)
		if nodeErr != nil {
			return nil, depth, work, nodeErr
		}
		for _, candidate := range pending {
			nextID := candidate.nextID
			if nodes[nextID] == nil {
				edge := candidate.edge
				addGap(CallPathGap{Code: "external_boundary", From: edge.From, To: edge.To, BreakpointNodeID: candidate.breakpoint, TargetNodeID: targetID, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), EvidenceEdges: evidenceEdges(edge, policy), Confidence: callPathBoundaryConfidence(edge)})
				continue
			}
			if _, seen := distances[nextID]; seen {
				if distances[nextID] == depth+1 {
					parents[nextID] = append(parents[nextID], candidate.edge)
				}
				continue
			}
			if result.Stats.VisitedStates >= policy.Budget.MaxStates {
				result.Truncated = true
				result.Stats.TruncationReasons = appendCallPathUnique(result.Stats.TruncationReasons, "max_states")
				addGap(CallPathGap{Code: "max_states", From: candidate.edge.From, To: candidate.edge.To, BreakpointNodeID: candidate.breakpoint, TargetNodeID: targetID, Kind: candidate.edge.Kind, Origin: candidate.edge.Origin, Vias: append([]string(nil), candidate.edge.Vias...), EvidenceEdges: evidenceEdges(candidate.edge, policy), Confidence: callPathEdgeConfidence(candidate.edge), Truncated: true, LowerBound: intPointer(depth + 1)})
				continue
			}
			distances[nextID] = depth + 1
			result.Stats.VisitedStates++
			parents[nextID] = append(parents[nextID], candidate.edge)
			next = append(next, nextID)
		}
	}
	if depth == 0 && len(next) == 0 {
		for _, id := range frontier {
			code := "source_no_out_edges"
			if reverseDirection {
				code = "target_no_in_edges"
			}
			addGap(CallPathGap{Code: code, From: id, To: id, BreakpointNodeID: id, TargetNodeID: targetID})
		}
	}
	sort.Strings(next)
	return next, depth + 1, work, nil
}
func (t *Tracer) candidateCallPathEdges(ctx context.Context, edge *basetypes.Edge, reverse bool, policy CallPathPolicy) ([]*basetypes.Edge, bool, error) {
	// Reverse traversal cannot safely materialize predecessors from a forward
	// unresolved target. It keeps the boundary as evidence and only forward
	// audit traversal follows structured candidate IDs.
	if reverse || edge == nil || !callCandidateExpansionEnabled(policy) {
		return nil, false, nil
	}
	ids := traverse.CandidateNodeIDsFromEdge(edge)
	if len(ids) == 0 {
		return nil, false, nil
	}
	truncated := len(ids) > policy.Budget.MaxCandidates
	if len(ids) > policy.Budget.MaxCandidates {
		ids = ids[:policy.Budget.MaxCandidates]
	}
	nodes, err := t.nodesByIDs(ctx, ids)
	if err != nil {
		return nil, truncated, err
	}
	result := make([]*basetypes.Edge, 0, len(ids))
	for _, id := range ids {
		if id == "" || nodes[id] == nil {
			continue
		}
		clone := *edge
		clone.To = id
		clone.Meta = traverse.CloneQueryMeta(edge.Meta)
		clone.Meta[traverse.QueryCandidateBranchMeta] = true
		result = append(result, &clone)
	}
	return result, truncated, nil
}
func callCandidateExpansionEnabled(policy CallPathPolicy) bool {
	if !policy.IncludeDynamicCandidates {
		return false
	}
	return len(policy.Confidence.States) == 0 || traverse.ContainsResolutionState(policy.Confidence.States, StateCandidate)
}
func isDynamicCallEdge(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	return basetypes.DynamicCallFactFromEdge(edge).IsDynamic() || edge.Meta[basetypes.MetaDynShape] != nil
}

type callPathCandidate struct {
	edge       *basetypes.Edge
	nextID     string
	breakpoint string
}

func (t *Tracer) nodesByIDs(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	if len(ids) == 1 {
		node, err := t.view.ContextReader().GetNodeContext(ctx, ids[0])
		if err != nil {
			return nil, err
		}
		return map[string]*basetypes.Node{ids[0]: node}, nil
	}
	return t.view.ContextReader().GetNodesByIDsContext(ctx, ids)
}
func (t *Tracer) edgesBatch(ctx context.Context, ids []string, reverse bool, policy CallPathPolicy) (map[string][]*basetypes.Edge, error) {
	viewPolicy := Policy{
		Profile: policy.Profile, IncludeRouteHandlers: policy.IncludeRouteHandlers, IncludeMethodDispatch: policy.IncludeMethodDispatch,
		IncludeDynamicCandidates: policy.IncludeDynamicCandidates, AllowedLayers: policy.AllowedLayers, Confidence: policy.Confidence,
		Budget: Budget{MaxCandidates: policy.Budget.MaxCandidates},
	}
	if reverse {
		return t.view.IncomingEvidenceContextBatch(ctx, ids, viewPolicy)
	}
	return t.view.OutgoingEvidenceContextBatch(ctx, ids, viewPolicy)
}
