package resolution

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// CandidateDecision builds a deterministic unresolved or ambiguous decision.
func CandidateDecision(candidates []Candidate, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	stable := normalizeCandidates(candidates)
	state := basetypes.ResolutionUnresolved
	if len(stable) > 1 {
		state = basetypes.ResolutionAmbiguous
	}
	return Decision{State: state, Candidates: stable, Evidence: evidence, Origin: origin, Reason: reason}
}

// ResolvedDecision builds an exact-target decision.
func ResolvedDecision(target *basetypes.Node, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	return Decision{State: basetypes.ResolutionResolved, Target: target, Evidence: evidence, Origin: origin, Reason: reason}
}

// RefineCandidates intersects a provider result with an existing candidate projection.
// An active empty intersection tells later providers to preserve the earlier evidence.
func RefineCandidates(candidates []*basetypes.Node, existingIDs []string) ([]*basetypes.Node, bool) {
	if len(existingIDs) == 0 {
		return candidates, false
	}
	wanted := make(map[string]struct{}, len(existingIDs))
	for _, id := range existingIDs {
		if id != "" {
			wanted[id] = struct{}{}
		}
	}
	result := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		if _, ok := wanted[candidate.ID]; ok {
			result = append(result, candidate)
		}
	}
	return result, true
}

// ExistingCandidateIDs reads the stable candidate projection used for monotonic refinement.
func ExistingCandidateIDs(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	if ids, ok := edge.Meta[basetypes.MetaCandidateIDs].([]string); ok {
		return append([]string(nil), ids...)
	}
	if evidence, ok := edge.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence); ok {
		ids := make([]string, 0, len(evidence))
		for _, item := range evidence {
			if item.CandidateID != "" {
				ids = append(ids, item.CandidateID)
			}
		}
		return ids
	}
	return nil
}

// Apply writes one decision to the persisted main edge without materializing candidate branches.
func (decision Decision) Apply(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	if decision.State == basetypes.ResolutionResolved && decision.Target != nil {
		edge.To = decision.Target.ID
		edge.ResolutionState = basetypes.ResolutionResolved
		edge.ResolutionEvidence |= decision.Evidence
		if decision.Origin != "" {
			edge.Origin = decision.Origin
		}
		clearCandidateMeta(edge)
		return true
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	edge.ResolutionState = decision.State
	edge.ResolutionEvidence |= decision.Evidence
	if decision.Origin != "" {
		edge.Origin = decision.Origin
	}
	ids := make([]string, 0, len(decision.Candidates))
	evidence := make([]basetypes.CandidateEvidence, 0, len(decision.Candidates))
	for _, candidate := range decision.Candidates {
		ids = append(ids, candidate.Node.ID)
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID: candidate.Node.ID, MatchType: candidate.MatchType, Reason: candidate.Reason,
			ImportPath: candidate.ImportPath, ImportedName: candidate.ImportedName,
		})
	}
	edge.Meta[basetypes.MetaCandidateCount] = len(ids)
	edge.Meta[basetypes.MetaCandidateIDs] = ids
	edge.Meta[basetypes.MetaCandidateSource] = decision.Reason
	edge.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
	edge.Meta[basetypes.MetaCandidateEvidence] = evidence
	return true
}

// normalizeCandidates deduplicates candidates by canonical node ID and sorts them.
func normalizeCandidates(candidates []Candidate) []Candidate {
	byID := make(map[string]Candidate, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node == nil || candidate.Node.ID == "" {
			continue
		}
		if _, exists := byID[candidate.Node.ID]; !exists {
			byID[candidate.Node.ID] = candidate
		}
	}
	result := make([]Candidate, 0, len(byID))
	for _, candidate := range byID {
		result = append(result, candidate)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Node.ID < result[j].Node.ID })
	return result
}

// clearCandidateMeta removes stale unresolved candidate projections after exact resolution.
func clearCandidateMeta(edge *basetypes.Edge) {
	if edge.Meta == nil {
		return
	}
	delete(edge.Meta, basetypes.MetaCandidateCount)
	delete(edge.Meta, basetypes.MetaCandidateIDs)
	delete(edge.Meta, basetypes.MetaCandidateSource)
	delete(edge.Meta, basetypes.MetaCandidateEvidence)
}
