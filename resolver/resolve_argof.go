package resolver

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

// resolveArgOfByCallsite aligns argument ownership edges to the resolved calls target at the same callsite.
func (r *Resolver) resolveArgOfByCallsite(e *basetypes.Edge, targetName string) bool {
	if r == nil || r.graph == nil || e == nil || targetName == "" {
		return false
	}
	for call := range r.graph.EdgesByKind(basetypes.EdgeCalls) {
		if !sameCallsite(e, call) {
			continue
		}
		if !resolvedCallTargetMatches(call, targetName) {
			continue
		}
		if e.To == call.To {
			return promoteEdgeResolutionFromCall(e, call)
		}
		e.To = call.To
		e.Source = call.Source
		e.Confidence = call.Confidence
		e.Origin = call.Origin
		return true
	}
	return false
}

// sameCallsite checks whether two edges originate from the same source callsite.
func sameCallsite(left, right *basetypes.Edge) bool {
	if left == nil || right == nil {
		return false
	}
	return filepath.ToSlash(left.SourceFile) == filepath.ToSlash(right.SourceFile) && left.Line == right.Line
}

// resolvedCallTargetMatches checks whether the call target is resolved and matches the specified symbol name.
func resolvedCallTargetMatches(call *basetypes.Edge, targetName string) bool {
	if call == nil || basetypes.IsUnresolvedTarget(call.To) {
		return false
	}
	tn := basetypes.ParseUnifiedNodeID(call.To)
	method := tn.Method
	if method == "" {
		method = tn.Name
	}
	return method == targetName
}

// promoteEdgeResolutionFromCall promotes the confidence and origin of the dataflow edge at the same callsite to the resolved call edge.
func promoteEdgeResolutionFromCall(edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil || edge.Origin == call.Origin {
		return false
	}
	edge.Source = call.Source
	edge.Confidence = call.Confidence
	edge.Origin = call.Origin
	return true
}
