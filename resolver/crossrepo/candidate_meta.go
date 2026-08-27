package crossrepo

import (
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// annotateCandidateMeta records candidate set metadata for low-confidence cross-repo candidate resolution.
func annotateCandidateMeta(e *basetypes.Edge, candidates []*basetypes.Node, source string) {
	if e == nil {
		return
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		inputs = append(inputs, resolution.Candidate{Node: candidate, MatchType: "cross_repo_candidate", Reason: source})
	}
	if len(inputs) == 0 {
		return
	}
	origin := e.Origin
	if origin == "" {
		origin = basetypes.OriginTextMatched
	}
	resolution.CandidateDecision(inputs, basetypes.EvidenceWorkspaceIndex|basetypes.EvidenceHeuristic, origin, source).Apply(e)
}
