package callresolution

import (
	"github.com/winezer0/parser/basetypes"
)

const inheritedReceiverRank = 1000

// ReceiverFacts exposes receiver relationships without exposing resolver state.
type ReceiverFacts interface {
	CandidateType(*basetypes.Node) string
	ExactScopeMatches(*basetypes.Node, string) bool
	PromotedMethodDepth(string, *basetypes.Node) (int, bool)
	CandidateLanguage(*basetypes.Node) string
	HasScopedAncestor(string, *basetypes.Node) bool
}

// ReceiverRequest contains one receiver-candidate decision.
type ReceiverRequest struct {
	Candidates   []*basetypes.Node
	ReceiverType string
	Facts        ReceiverFacts
}

// ReceiverResult describes an unambiguous receiver candidate.
type ReceiverResult struct {
	Candidate *basetypes.Node
	Origin    string
	Rank      int
}

// RankReceiver applies exact, promoted Go method, and inherited method precedence.
func RankReceiver(request ReceiverRequest, candidate *basetypes.Node) (int, string, bool) {
	if candidate == nil || request.Facts == nil || request.ReceiverType == "" {
		return 0, "", false
	}
	candidateType := request.Facts.CandidateType(candidate)
	if candidateType == "" {
		return 0, "", false
	}
	if candidateType == request.ReceiverType {
		if request.Facts.ExactScopeMatches(candidate, request.ReceiverType) {
			return 0, basetypes.OriginASTResolved, true
		}
		return 0, "", false
	}
	if depth, ok := request.Facts.PromotedMethodDepth(request.ReceiverType, candidate); ok && request.Facts.CandidateLanguage(candidate) == basetypes.LanguageGo {
		return depth, basetypes.OriginASTResolved, true
	}
	if request.Facts.CandidateLanguage(candidate) != "" && request.Facts.HasScopedAncestor(request.ReceiverType, candidate) {
		return inheritedReceiverRank, basetypes.OriginASTResolved, true
	}
	return 0, "", false
}

// SelectReceiver returns the strongest candidate unless the best rank is ambiguous.
func SelectReceiver(request ReceiverRequest) ReceiverResult {
	result := ReceiverResult{}
	bestRank := int(^uint(0) >> 1)
	ambiguous := false
	for _, candidate := range request.Candidates {
		if candidate == nil || candidate.Kind != basetypes.KindMethod {
			continue
		}
		rank, origin, ok := RankReceiver(request, candidate)
		if ok && rank < bestRank {
			result = ReceiverResult{Candidate: candidate, Origin: origin, Rank: rank}
			bestRank = rank
			ambiguous = false
		} else if ok && rank == bestRank && result.Candidate != nil && candidate.ID != result.Candidate.ID {
			ambiguous = true
		}
	}
	if ambiguous {
		return ReceiverResult{}
	}
	return result
}
