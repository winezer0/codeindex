package crossrepo

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// annotateCandidateMeta records candidate set metadata for low-confidence cross-repo candidate resolution.
func annotateCandidateMeta(e *basetypes.Edge, candidates []*basetypes.Node, source string, confidence float64) {
	if e == nil {
		return
	}
	ids := candidateIDs(candidates)
	if len(ids) == 0 {
		return
	}
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	e.Meta[basetypes.MetaCandidateCount] = len(ids)
	e.Meta[basetypes.MetaCandidateIDs] = ids
	e.Meta[basetypes.MetaCandidateSource] = source
	e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
	if e.Origin == "" {
		e.Origin = basetypes.OriginTextMatched
	}
	e.Meta[basetypes.MetaCandidateEvidence] = candidateEvidence(candidates, confidence, source)
}

func candidateEvidence(candidates []*basetypes.Node, confidence float64, reason string) []basetypes.CandidateEvidence {
	evidence := make([]basetypes.CandidateEvidence, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || candidate.ID == "" {
			continue
		}
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID: candidate.ID,
			MatchType:   "cross_repo_candidate",
			Reason:      reason,
		})
	}
	return evidence
}

// candidateIDs extracts deduplicated and sorted candidate node IDs.
func candidateIDs(candidates []*basetypes.Node) []string {
	seen := make(map[string]struct{})
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || candidate.ID == "" {
			continue
		}
		if _, ok := seen[candidate.ID]; ok {
			continue
		}
		seen[candidate.ID] = struct{}{}
		ids = append(ids, candidate.ID)
	}
	sort.Strings(ids)
	return ids
}
