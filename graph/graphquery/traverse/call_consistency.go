package traverse

import (
	"context"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// callConsistency reuses actual Calls evidence within one traversal snapshot.
// Missing calls never prove unreachability; only identified contradictions reject bindings.
type callConsistency struct {
	view      *GraphView
	calls     map[string][]*basetypes.Edge
	limited   map[string]bool
	remaining int
	owners    int
}

// newCallConsistency bounds independent evidence reads using the existing query budget.
func newCallConsistency(view *GraphView, policy Policy) *callConsistency {
	return &callConsistency{view: view, calls: make(map[string][]*basetypes.Edge), limited: make(map[string]bool), remaining: policy.Budget.MaxEdges, owners: policy.Budget.MaxStates}
}

// filter checks concrete synchronous value bindings against their actual owner's calls.
func (c *callConsistency) filter(ctx context.Context, edges []*basetypes.Edge) ([]*basetypes.Edge, []bindingGap, error) {
	var gaps []bindingGap
	result := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		frame, inspect := consistencyFrame(edge)
		if !inspect {
			result = append(result, edge)
			continue
		}
		calls, cached := c.calls[frame.Caller]
		if !cached && c.remaining > 0 && c.owners > 0 {
			rows, err := c.view.OutgoingContextBatch(ctx, []string{frame.Caller}, Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: Budget{MaxCandidates: 1}})
			if err != nil {
				return nil, nil, err
			}
			calls = rows[frame.Caller]
			if len(calls) > c.remaining {
				c.limited[frame.Caller] = true
				calls = calls[:c.remaining]
			}
			c.remaining -= len(calls)
			c.owners--
			c.calls[frame.Caller] = calls
			cached = true
		}
		matched, conflict := compatibleCallEvidence(frame, edge, calls)
		if conflict && !matched && !c.limited[frame.Caller] {
			continue
		}
		if !matched {
			candidate := graphcopy.CloneEdge(edge)
			if candidate.Meta == nil {
				candidate.Meta = make(map[string]any)
			}
			candidate.Meta[basetypes.MetaCandidate] = true
			candidate.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
			code := gapCallSiteMissing
			if c.limited[frame.Caller] || !cached && (c.remaining <= 0 || c.owners <= 0) {
				code = basetypes.GapValueContextBudget
			}
			gaps = append(gaps, bindingGap{Code: code, Edge: edge})
			edge = candidate
		}
		result = append(result, edge)
	}
	return result, gaps, nil
}

// consistencyFrame excludes execution, callback, async and shared-state relations.
func consistencyFrame(edge *basetypes.Edge) (taintCallFrame, bool) {
	if edge == nil {
		return taintCallFrame{}, false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if isAsyncCallMode(fact.Mode) || validCallbackProjection(edge) || isCallbackCandidate(edge) ||
		edge.Meta[basetypes.MetaAsyncCallbackInvocation] == true {
		return taintCallFrame{}, false
	}
	callee := fact.CalleeTarget
	switch edge.Kind {
	case basetypes.EdgeReturnsTo:
		if callee == "" {
			callee = edge.From
		}
	case basetypes.EdgeArgOf:
		if callee == "" {
			callee = edge.To
		}
	case basetypes.EdgeValueFlow:
		if edge.Meta[basetypes.MetaContentModel] == nil || !fact.HasReturnIndex {
			return taintCallFrame{}, false
		}
	default:
		return taintCallFrame{}, false
	}
	frame := taintCallFrame{Caller: fact.CallerCallable, Callee: callee, CallSiteID: dataflowCallSite(fact), OccurrenceID: fact.OccurrenceID}
	return frame, frame.Caller != "" && basetypes.IsResolvedTarget(frame.Callee) &&
		basetypes.IsCallableNodeKind(basetypes.ToNodeFromID(frame.Callee).NodeKind) && frame.CallSiteID != ""
}

// compatibleCallEvidence shares permissive call matching and rejects only same-occurrence contradictions.
func compatibleCallEvidence(frame taintCallFrame, binding *basetypes.Edge, calls []*basetypes.Edge) (bool, bool) {
	conflict := false
	ambiguous := false
	for _, call := range calls {
		fact := basetypes.DataflowFactFromEdge(call)
		if frame.matchesCallContext(call, fact) {
			if !basetypes.IsResolvedEdge(call) || basetypes.IsCandidateValueEdge(call) {
				ambiguous = true
				continue
			}
			if callPositionConflicts(binding, call) {
				conflict = true
				continue
			}
			return true, false
		}
		if call.Kind != basetypes.EdgeCalls || call.From != frame.Caller || !basetypes.IsResolvedEdge(call) || basetypes.IsCandidateValueEdge(call) {
			continue
		}
		sameSite := frame.CallSiteID != "" && frame.CallSiteID == dataflowCallSite(fact)
		sameOccurrence := frame.OccurrenceID != "" && frame.OccurrenceID == fact.OccurrenceID
		if sameSite && sameOccurrence && call.To != frame.Callee &&
			binding.SourceFile == call.SourceFile && binding.Line == call.Line && binding.SourceCol == call.SourceCol {
			conflict = true
		}
	}
	return false, conflict && !ambiguous
}

// callPositionConflicts checks known positions without making absent positions mandatory.
func callPositionConflicts(binding, call *basetypes.Edge) bool {
	return binding.SourceFile != "" && call.SourceFile != "" && binding.SourceFile != call.SourceFile ||
		binding.Line > 0 && call.Line > 0 && binding.Line != call.Line ||
		binding.SourceCol > 0 && call.SourceCol > 0 && binding.SourceCol != call.SourceCol
}
