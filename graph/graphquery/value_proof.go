package graphquery

import (
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// ValueProofOf classifies a completed value path without converting query gaps into evidence.
func ValueProofOf(path Path) string {
	if !HasValueFlowEvidence(path) {
		return ""
	}
	if path.State != querypolicy.StateResolved {
		return basetypes.ValueProofCandidate
	}
	for i, edge := range path.Edges {
		if edge == nil || basetypes.IsCandidateValueEdge(edge) {
			return basetypes.ValueProofCandidate
		}
		if i > 0 && StructuralCallThrough(path.Edges[i-1], edge) {
			return basetypes.ValueProofCandidate
		}
		if i > 0 && path.Edges[i-1] != nil && path.Edges[i-1].Kind == basetypes.EdgeCalls &&
			edge.Kind == basetypes.EdgeReturnsTo && path.Edges[i-1].To == edge.From && !requestSourceReturn(edge) {
			return basetypes.ValueProofCandidate
		}
	}
	return basetypes.ValueProofVerified
}

// HasValueFlowEvidence distinguishes value-bearing paths from execution context.
func HasValueFlowEvidence(path Path) bool {
	for _, edge := range path.Edges {
		if edge != nil && IsValueFlowEdge(edge.Kind) {
			return true
		}
	}
	return false
}

// IsValueFlowEdge identifies value carriers rather than access or execution facts.
func IsValueFlowEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo,
		basetypes.EdgeCaptures, basetypes.EdgeSends, basetypes.EdgeRecvs:
		return true
	default:
		return false
	}
}

// requestSourceReturn recognizes an owned request origin, not opaque call propagation.
func requestSourceReturn(edge *basetypes.Edge) bool {
	fact := basetypes.DataflowFactFromEdge(edge)
	return IsRequestBindingCategory(fact.SemanticCategory) && fact.CallerCallable != "" && fact.HasReturnIndex &&
		(fact.CallSiteID != "" || (fact.SourceFile != "" && fact.Line > 0))
}

// IsRequestBindingCategory shares request-origin semantics across traversal and projection.
func IsRequestBindingCategory(category string) bool {
	switch category {
	case "query_get", "form_value", "path_value", "header_value", "body_value", "cookie_value", "request_binding":
		return true
	default:
		return false
	}
}

// StructuralCallThrough is connectivity, not evidence that an argument contributes to a return.
func StructuralCallThrough(first, second *basetypes.Edge) bool {
	if first == nil || second == nil {
		return false
	}
	if first.Kind == basetypes.EdgeReturnsTo && second.Kind == basetypes.EdgeArgOf {
		first, second = second, first
	}
	return first.Kind == basetypes.EdgeArgOf && second.Kind == basetypes.EdgeReturnsTo && first.To != "" && first.To == second.From
}
