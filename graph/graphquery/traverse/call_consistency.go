package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// callConsistency reuses actual Calls evidence within one traversal snapshot.
// Missing calls never prove unreachability; only identified contradictions reject bindings.
type callConsistency struct {
	view      *GraphView
	calls     map[string][]*basetypes.Edge
	limited   map[string]bool
	nodeKinds map[string]basetypes.NodeKind
	fields    map[string]string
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
		frame, inspect, err := c.consistencyFrame(ctx, edge)
		if err != nil {
			return nil, nil, err
		}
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
func (c *callConsistency) consistencyFrame(ctx context.Context, edge *basetypes.Edge) (taintCallFrame, bool, error) {
	if edge == nil {
		return taintCallFrame{}, false, nil
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if isAsyncCallMode(fact.Mode) || validCallbackProjection(edge) || isCallbackCandidate(edge) ||
		edge.Meta[basetypes.MetaAsyncCallbackInvocation] == true {
		return taintCallFrame{}, false, nil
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
			return taintCallFrame{}, false, nil
		}
	default:
		return taintCallFrame{}, false, nil
	}
	frame := taintCallFrame{Caller: fact.CallerCallable, Callee: callee, CallSiteID: dataflowCallSite(fact), OccurrenceID: fact.OccurrenceID}
	if frame.Caller == "" || frame.CallSiteID == "" {
		return frame, false, nil
	}
	kind, err := c.resolvedNodeKind(ctx, frame.Callee)
	return frame, basetypes.IsCallableNodeKind(kind), err
}

// resolvedNodeKind caches authoritative declaration kinds for this traversal.
func (c *callConsistency) resolvedNodeKind(ctx context.Context, id string) (basetypes.NodeKind, error) {
	if kind, known := c.nodeKinds[id]; known {
		return kind, nil
	}
	var kind basetypes.NodeKind
	if legacy := basetypes.ToNodeFromID(id); legacy.IsResolved {
		kind = legacy.NodeKind
	} else if _, err := basetypes.ParseNativeID(id); err == nil {
		node, err := graph_store.ReadNodeStrict(ctx, c.view.ContextReader(), id)
		if err != nil {
			return "", err
		}
		if node != nil {
			kind = node.Kind
		}
	}
	if c.nodeKinds == nil {
		c.nodeKinds = make(map[string]basetypes.NodeKind)
	}
	c.nodeKinds[id] = kind
	return kind, nil
}

// siblingReturn identifies a returned local value that must not enter a sibling execution edge.
func (c *callConsistency) siblingReturn(ctx context.Context, state pathState, edges []*basetypes.Edge, reverse bool) (bool, error) {
	if reverse || len(state.path.Edges) == 0 {
		return false, nil
	}
	previous := state.path.Edges[len(state.path.Edges)-1]
	if previous == nil || previous.Kind != basetypes.EdgeValueFlow || previous.To != state.node {
		return false, nil
	}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.From != previous.To {
			continue
		}
		from, err := c.resolvedNodeKind(ctx, previous.From)
		if err != nil || from != basetypes.KindLocal && from != basetypes.KindParam {
			return false, err
		}
		to, err := c.resolvedNodeKind(ctx, previous.To)
		return basetypes.IsCallableNodeKind(to), err
	}
	return false, nil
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
