package calltarget

import "github.com/winezer0/parser/basetypes"

func testCandidateEvidence(ids ...string) []basetypes.CandidateEvidence {
	result := make([]basetypes.CandidateEvidence, 0, len(ids))
	for _, id := range ids {
		result = append(result, basetypes.CandidateEvidence{CandidateID: id, Supports: []basetypes.CandidateSupport{{
			Origin: basetypes.OriginTextMatched, MatchType: basetypes.CandidateMatchName,
			ResolutionEvidence: basetypes.EvidenceHeuristic, Reason: "test",
		}}})
	}
	return result
}
