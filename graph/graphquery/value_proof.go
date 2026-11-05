package graphquery

import (
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// ValueProofOf classifies a completed value path without converting query gaps into evidence.
func ValueProofOf(path Path) string {
	if len(path.Edges) == 0 {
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
	}
	return basetypes.ValueProofVerified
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
