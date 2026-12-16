package traverse

import "github.com/winezer0/parser/basetypes"

// nameOnlyCandidateBoundary recognizes projected hypotheses supported only by a name and arity.
// Missing or unrecognized support remains conservative instead of being classified by API names.
func nameOnlyCandidateBoundary(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta[basetypes.MetaQueryCandidateBranch] != true {
		return false
	}
	evidence := CandidateEvidenceFromEdge(edge)
	if len(evidence) != 1 || len(evidence[0].Supports) == 0 {
		return false
	}
	for _, support := range evidence[0].Supports {
		switch support.MatchType {
		case basetypes.CandidateMatchName, basetypes.CandidateMatchMethodNameArity, basetypes.CandidateMatchFunctionNameArity:
		default:
			return false
		}
		if support.ResolutionEvidence & ^basetypes.EvidenceHeuristic != 0 {
			return false
		}
	}
	return true
}
