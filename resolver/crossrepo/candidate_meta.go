package crossrepo

import (
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// annotateCandidateMeta records candidate set metadata for low-confidence cross-repo candidate resolution.
func annotateCandidateMeta(e *basetypes.Edge, candidates []*basetypes.Node, source string) resolution.ApplyResult {
	if e == nil {
		return resolution.ApplyResult{}
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		inputs = append(inputs, resolution.Candidate{Node: candidate, Supports: []basetypes.CandidateSupport{
			resolution.Support(basetypes.CandidateMatchNameOrPath, source, basetypes.OriginTextMatched, basetypes.EvidenceWorkspaceIndex|basetypes.EvidenceHeuristic, "", ""),
		}})
	}
	if len(inputs) == 0 {
		return resolution.ApplyResult{}
	}
	origin := e.Origin
	if origin == "" {
		origin = basetypes.OriginTextMatched
	}
	decision := resolution.DiscoveryDecision(inputs, resolution.DefaultCandidateLimit, basetypes.EvidenceWorkspaceIndex|basetypes.EvidenceHeuristic, origin, basetypes.ResolverReasonAmbiguousFallback)
	decision.Source = source
	return decision.Apply(e)
}
