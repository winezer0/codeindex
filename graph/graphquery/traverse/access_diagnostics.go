package traverse

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// accessDiagnosticNature identifies exclusions justified by the current value-query state.
// It borrows the existing Calls cache and never uses an unrelated successful path as proof.
func (c *callConsistency) accessDiagnosticNature(ctx context.Context, gap bindingGap, state pathState, reverse bool) (analysiscontract.DiagnosticNature, error) {
	prefix := state.path
	read := gap.Edge
	if reverse && gap.Code == analysiscontract.GapAccessValueFlowUnproven && sourceContextAccessExcluded(state, read) {
		return analysiscontract.DiagnosticFiltered, nil
	}
	if !reverse || gap.Code != analysiscontract.GapAccessValueFlowUnproven || read == nil || read.Kind != basetypes.EdgeReads ||
		read.SourceFile == "" || read.Line <= 0 || read.SourceCol <= 0 || !basetypes.IsResolvedEdge(read) ||
		basetypes.IsCandidateValueEdge(read) || len(prefix.Nodes) == 0 || c.limited[read.To] {
		return analysiscontract.NormalizeDiagnosticNature("", gap.Code, false), nil
	}
	for _, binding := range prefix.Edges {
		if !queriedArgumentBinding(binding, read, prefix.Nodes[0]) {
			continue
		}
		if len(c.calls[read.To]) == 0 {
			continue
		}
		field, err := c.accessField(ctx, read.From)
		if err != nil {
			return "", err
		}
		for _, call := range c.calls[read.To] {
			if receiverSelectionMatches(read, binding, call, field) {
				return analysiscontract.DiagnosticFiltered, nil
			}
		}
	}
	return analysiscontract.DiagnosticMissing, nil
}

// accessField resolves a reached field in the traversal snapshot.
func (c *callConsistency) accessField(ctx context.Context, id string) (string, error) {
	if name, ok := c.fields[id]; ok {
		return name, nil
	}
	if c.fields == nil {
		c.fields = make(map[string]string)
	}
	var name string
	if _, err := basetypes.ParseNativeID(id); err == nil {
		node, err := graph_store.ReadNodeStrict(ctx, c.view.ContextReader(), id)
		if err != nil {
			return "", err
		}
		if node != nil && node.Kind == basetypes.KindField {
			name = node.Name
		}
	} else if historical := basetypes.ToNodeFromID(id); historical.NodeKind == basetypes.KindField {
		name = historical.Name
	}
	c.fields[id] = name
	return name, nil
}

// sourceContextAccessExcluded recognizes the existing request-source termination boundary.
// Once that exact source invocation has unwound, traversal only checks entry context;
// incidental accesses in its caller are not additional value-propagation branches.
func sourceContextAccessExcluded(state pathState, read *basetypes.Edge) bool {
	if read == nil || read.Kind != basetypes.EdgeReads || read.To != state.node || !state.source.valid() || len(state.callFrames) != 0 ||
		read.SourceFile == "" || read.Line <= 0 || read.SourceCol <= 0 || !basetypes.IsResolvedEdge(read) || basetypes.IsCandidateValueEdge(read) {
		return false
	}
	for _, edge := range state.path.Edges {
		binding, ok := sourceBindingFromEdge(edge, state.node)
		if !ok || binding != state.source || !basetypes.IsResolvedEdge(edge) || basetypes.IsCandidateValueEdge(edge) || edge.SourceFile != read.SourceFile {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.CallSiteID == "" || fact.OccurrenceID == "" || !fact.HasReturnIndex || edge.Line <= 0 || edge.SourceCol <= 0 || isAsyncCallMode(fact.Mode) || fact.AsyncCallbackInvocation || isCallbackCandidate(edge) {
			continue
		}
		frame, _ := reverseCallFrameFromReturn(edge, fact)
		for _, call := range state.path.Edges {
			if sourceContextInvocationMatches(call, frame, fact) {
				return true
			}
		}
	}
	return false
}

// sourceContextInvocationMatches requires the actual resolved source call in this prefix.
func sourceContextInvocationMatches(call *basetypes.Edge, frame taintCallFrame, returned basetypes.DataflowFact) bool {
	if call == nil || !basetypes.IsResolvedEdge(call) || basetypes.IsCandidateValueEdge(call) || isCallbackCandidate(call) {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(call)
	return frame.matchesCallContext(call, fact) && fact.CallSiteID == returned.CallSiteID && fact.OccurrenceID == returned.OccurrenceID &&
		call.SourceFile == returned.SourceFile && call.Line == returned.Line && call.SourceCol == returned.SourceCol &&
		!isAsyncCallMode(fact.Mode) && !fact.AsyncCallbackInvocation
}

// queriedArgumentBinding requires an independently bound value at this exact selected sink.
func queriedArgumentBinding(binding, read *basetypes.Edge, sink string) bool {
	if binding == nil || binding.Kind != basetypes.EdgeArgOf || binding.To != sink || binding.From == read.From ||
		binding.SourceFile != read.SourceFile || binding.Line != read.Line || binding.SourceCol <= 0 || basetypes.IsCandidateValueEdge(binding) {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(binding)
	if isAsyncCallMode(fact.Mode) || fact.AsyncCallbackInvocation || validCallbackProjection(binding) || isCallbackCandidate(binding) {
		return false
	}
	return fact.CallerCallable == read.To && fact.HasArgIndex && basetypes.IsKnownParameterIndex(fact.ArgIndex) &&
		fact.CallSiteID != "" && fact.OccurrenceID != ""
}

// receiverSelectionMatches proves the selected field's span belongs to the call receiver.
func receiverSelectionMatches(read, binding, call *basetypes.Edge, field string) bool {
	if call == nil || call.Kind != basetypes.EdgeCalls || call.From != read.To || call.To != binding.To ||
		call.SourceFile != read.SourceFile || call.Line != read.Line || call.SourceCol != binding.SourceCol ||
		!basetypes.IsResolvedEdge(call) || basetypes.IsCandidateValueEdge(call) || callPositionConflicts(binding, call) ||
		call.Meta[basetypes.MetaReceiverMayVary] == true {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(binding)
	callFact := basetypes.DataflowFactFromEdge(call)
	if callFact.CallSiteID != fact.CallSiteID || callFact.OccurrenceID != fact.OccurrenceID {
		return false
	}
	receiver, _ := call.Meta[basetypes.MetaReceiverPath].(string)
	if field == "" || !strings.HasSuffix(receiver, "."+field) || call.SourceCol <= 0 {
		return false
	}
	// Some semantic readers anchor the access at the selector start, while others
	// point at the selected member; the exact receiver path and call identity bound both.
	memberStart := call.SourceCol + len(receiver) - len(field)
	return read.SourceCol == call.SourceCol || read.SourceCol == memberStart
}
