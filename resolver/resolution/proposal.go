package resolution

import (
	"fmt"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// ProposalCapability limits the state transitions a candidate provider may request.
type ProposalCapability string

const (
	// CapabilityDiscovery may add possible candidates and supports.
	CapabilityDiscovery ProposalCapability = "discovery"
	// CapabilityNarrowing may remove candidates only through explicit conflicts.
	CapabilityNarrowing ProposalCapability = "narrowing"
	// CapabilityAuthoritative may confirm one exact target.
	CapabilityAuthoritative ProposalCapability = "authoritative"
)

// Proposal is one normalized provider contribution to a resolution round.
type Proposal struct {
	Capability  ProposalCapability
	Candidates  []Candidate
	RejectedIDs []string
	Target      *basetypes.Node
	Evidence    basetypes.ResolutionEvidence
	Origin      string
	Reason      string
}

// AdjudicateProposals deterministically merges one complete provider round.
func AdjudicateProposals(proposals []Proposal, limit int) (Decision, error) {
	discovered := make([]Candidate, 0)
	rejected := make(map[string]struct{})
	authoritative := make(map[string]*basetypes.Node)
	var common basetypes.ResolutionEvidence
	for _, proposal := range proposals {
		common |= proposal.Evidence
		switch proposal.Capability {
		case CapabilityDiscovery:
			if proposal.Target != nil || len(proposal.RejectedIDs) > 0 {
				return Decision{}, fmt.Errorf("discovery proposal exceeded its capability")
			}
			discovered = append(discovered, proposal.Candidates...)
		case CapabilityNarrowing:
			if proposal.Target != nil || len(proposal.Candidates) > 0 {
				return Decision{}, fmt.Errorf("narrowing proposal exceeded its capability")
			}
			for _, id := range proposal.RejectedIDs {
				if id != "" {
					rejected[id] = struct{}{}
				}
			}
		case CapabilityAuthoritative:
			if len(proposal.Candidates) > 0 || len(proposal.RejectedIDs) > 0 || proposal.Target == nil {
				return Decision{}, fmt.Errorf("authoritative proposal requires exactly one target")
			}
			authoritative[proposal.Target.ID] = proposal.Target
		default:
			return Decision{}, fmt.Errorf("unknown proposal capability %q", proposal.Capability)
		}
	}
	if len(authoritative) == 1 {
		for _, target := range authoritative {
			return ResolvedDecision(target, common, strongestAuthoritativeOrigin(proposals), authoritativeReason(proposals)), nil
		}
	}
	filtered := filterRejectedCandidates(normalizeCandidates(discovered), rejected)
	if len(authoritative) == 0 && len(filtered) == 1 && CandidateMeetsPromotionFloor(filtered[0]) {
		candidate := filtered[0]
		decision := ResolvedDecision(candidate.Node, common, strongestCandidateOrigin(candidate), candidateReason(proposals))
		decision.Supports = append([]basetypes.CandidateSupport(nil), candidate.Supports...)
		return decision, nil
	}
	decision := BoundedCandidateDecision(filtered, limit, common, conservativeCandidateOrigin(proposals), candidateReason(proposals))
	decision.Conflict = len(authoritative) > 1
	if decision.Conflict {
		for _, target := range sortedTargets(authoritative) {
			decision.Candidates = append(decision.Candidates, Candidate{Node: target, Supports: []basetypes.CandidateSupport{
				Support(basetypes.CandidateMatchName, decision.Reason, decision.Origin, common, "", ""),
			}})
		}
		decision = BoundedCandidateDecision(decision.Candidates, limit, common, decision.Origin, decision.Reason)
		decision.Conflict = true
	}
	return decision, nil
}

// DiscoveryDecision sends one candidate provider result through the shared adjudicator.
func DiscoveryDecision(candidates []Candidate, limit int, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	decision, err := AdjudicateProposals([]Proposal{{
		Capability: CapabilityDiscovery, Candidates: candidates, Evidence: evidence, Origin: origin, Reason: reason,
	}}, limit)
	if err != nil {
		return Decision{State: basetypes.ResolutionUnresolved, Conflict: true, Reason: err.Error(), Source: reason}
	}
	return decision
}

// AuthoritativeDecision sends an exact binding through the shared adjudicator.
func AuthoritativeDecision(target *basetypes.Node, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	decision, err := AdjudicateProposals([]Proposal{{
		Capability: CapabilityAuthoritative, Target: target, Evidence: evidence, Origin: origin, Reason: reason,
	}}, DefaultCandidateLimit)
	if err != nil {
		return Decision{State: basetypes.ResolutionUnresolved, Conflict: true, Reason: err.Error(), Source: reason}
	}
	return decision
}

// CandidateMeetsPromotionFloor allows unique promotion only from independently identifying evidence.
func CandidateMeetsPromotionFloor(candidate Candidate) bool {
	if candidate.Node == nil || basetypes.IsCandidateNode(candidate.Node) {
		return false
	}
	for _, support := range candidate.Supports {
		switch support.MatchType {
		case basetypes.CandidateMatchModuleIdentity:
			if support.ResolutionEvidence&(basetypes.EvidenceModuleBinding|basetypes.EvidenceManifest) != 0 {
				return true
			}
		case basetypes.CandidateMatchCodeUnit:
			if support.ResolutionEvidence&basetypes.EvidenceLexicalScope != 0 {
				return true
			}
		}
	}
	return false
}

func strongestCandidateOrigin(candidate Candidate) string {
	origin := ""
	for _, support := range candidate.Supports {
		if basetypes.OriginScore(support.Origin) > basetypes.OriginScore(origin) {
			origin = support.Origin
		}
	}
	if origin == "" {
		origin = basetypes.OriginASTInferred
	}
	return origin
}

func filterRejectedCandidates(candidates []Candidate, rejected map[string]struct{}) []Candidate {
	result := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if _, exists := rejected[candidate.Node.ID]; !exists {
			result = append(result, candidate)
		}
	}
	return result
}

func sortedTargets(values map[string]*basetypes.Node) []*basetypes.Node {
	ids := make([]string, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	result := make([]*basetypes.Node, 0, len(ids))
	for _, id := range ids {
		result = append(result, values[id])
	}
	return result
}

func strongestAuthoritativeOrigin(proposals []Proposal) string {
	origin := ""
	for _, proposal := range proposals {
		if proposal.Capability == CapabilityAuthoritative && basetypes.OriginScore(proposal.Origin) > basetypes.OriginScore(origin) {
			origin = proposal.Origin
		}
	}
	return origin
}

func conservativeCandidateOrigin(proposals []Proposal) string {
	origin := basetypes.OriginTextMatched
	for _, proposal := range proposals {
		if proposal.Origin == basetypes.OriginSpeculative {
			return basetypes.OriginSpeculative
		}
		if proposal.Evidence & ^basetypes.EvidenceHeuristic != 0 {
			origin = basetypes.OriginASTInferredFallback
		}
	}
	return origin
}

func authoritativeReason(proposals []Proposal) string {
	for _, proposal := range proposals {
		if proposal.Capability == CapabilityAuthoritative && proposal.Reason != "" {
			return proposal.Reason
		}
	}
	return basetypes.ResolverReasonResolvedTarget
}

func candidateReason(proposals []Proposal) string {
	reasons := make([]string, 0, len(proposals))
	for _, proposal := range proposals {
		if proposal.Reason != "" {
			reasons = append(reasons, proposal.Reason)
		}
	}
	sort.Strings(reasons)
	if len(reasons) > 0 {
		return reasons[0]
	}
	return basetypes.ResolverReasonAmbiguousFallback
}
