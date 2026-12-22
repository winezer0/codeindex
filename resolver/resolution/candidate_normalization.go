package resolution

import (
	"sort"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
)

// currentIdentityExclusions reevaluates incoming and retained canonical identities at the shared writer boundary.
func currentIdentityExclusions(edge *basetypes.Edge, candidates []Candidate) ([]basetypes.CandidateExclusion, error) {
	var exclusions []basetypes.CandidateExclusion
	for _, candidate := range candidates {
		if conflict, found := callresolution.CandidateIdentityConflict(edge, nil, candidate.Node); found {
			exclusions = append(exclusions, conflict)
		}
	}
	for _, id := range ExistingCandidateIDs(edge) {
		target := basetypes.ToNodeFromID(id)
		node := &basetypes.Node{ID: id, Kind: target.NodeKind, Language: target.Language}
		if conflict, found := callresolution.CandidateIdentityConflict(edge, nil, node); found {
			exclusions = append(exclusions, conflict)
		}
	}
	if len(exclusions) == 0 {
		return nil, nil
	}
	previous, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
	if err != nil {
		return nil, err
	}
	frozen, err := basetypes.FreezeCandidateExclusions(append(previous, exclusions...))
	if err != nil {
		return nil, err
	}
	edge.Meta[basetypes.MetaCandidateExclusions] = frozen
	return exclusions, nil
}

// excludeProvenCandidateConflicts removes only conflicts established for the current decision.
func excludeProvenCandidateConflicts(edge *basetypes.Edge, candidates []Candidate, exclusions []basetypes.CandidateExclusion) ([]Candidate, []string) {
	rejected := make(map[string]bool)
	for _, exclusion := range exclusions {
		packageConflict := exclusion.Reason == basetypes.CandidateExclusionPackagePathConflict && exclusion.Evidence&basetypes.EvidenceExplicitImport != 0
		receiverConflict := exclusion.Reason == basetypes.CandidateExclusionReceiverTypeConflict && exclusion.Evidence&basetypes.EvidenceReceiverType != 0
		identityConflict := (exclusion.Reason == basetypes.CandidateExclusionLanguageConflict || exclusion.Reason == basetypes.CandidateExclusionRelationKindConflict) && exclusion.Evidence&basetypes.EvidenceTypeInference != 0
		if packageConflict || receiverConflict || identityConflict {
			rejected[exclusion.CandidateID] = true
		}
	}
	retained := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node != nil && !rejected[candidate.Node.ID] {
			retained = append(retained, candidate)
		}
	}
	var existing []string
	for _, id := range ExistingCandidateIDs(edge) {
		if !rejected[id] {
			existing = append(existing, id)
		}
	}
	return retained, existing
}

func normalizeCandidates(candidates []Candidate) []Candidate {
	byID := make(map[string]Candidate, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node == nil || candidate.Node.ID == "" {
			continue
		}
		if existing, exists := byID[candidate.Node.ID]; exists {
			byID[candidate.Node.ID] = mergeCandidates(existing, candidate)
			continue
		}
		byID[candidate.Node.ID] = candidate
	}
	result := make([]Candidate, 0, len(byID))
	for _, candidate := range byID {
		result = append(result, candidate)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Rank != result[j].Rank {
			return result[i].Rank > result[j].Rank
		}
		return result[i].Node.ID < result[j].Node.ID
	})
	return result
}

func normalizeCandidateIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func mergeCandidates(existing, incoming Candidate) Candidate {
	if incoming.Rank > existing.Rank {
		existing.Rank = incoming.Rank
	}
	id := ""
	if incoming.Node != nil {
		id = incoming.Node.ID
	} else if existing.Node != nil {
		id = existing.Node.ID
	}
	merged, err := basetypes.NormalizeCandidateEvidence([]basetypes.CandidateEvidence{
		{CandidateID: id, Supports: existing.Supports},
		{CandidateID: id, Supports: incoming.Supports},
	})
	if err == nil && len(merged) == 1 {
		existing.Supports = merged[0].Supports
	}
	if existing.Node == nil {
		existing.Node = incoming.Node
	}
	return existing
}

func addDefaultSupports(candidates []Candidate, evidence basetypes.ResolutionEvidence, origin, reason string) {
	for index := range candidates {
		if len(candidates[index].Supports) == 0 {
			candidates[index].Supports = []basetypes.CandidateSupport{Support(basetypes.CandidateMatchName, reason, origin, evidence, "", "")}
		}
	}
}

func mergePersistedCandidateEvidence(edge *basetypes.Edge, candidates []Candidate) []Candidate {
	if edge == nil || edge.Meta == nil {
		return candidates
	}
	byID := make(map[string]Candidate)
	values, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	if err == nil {
		for _, value := range values {
			byID[value.CandidateID] = Candidate{Supports: value.Supports}
		}
	}
	for index, candidate := range candidates {
		if previous, ok := byID[candidate.Node.ID]; ok {
			candidates[index] = mergeCandidates(previous, candidate)
			candidates[index].Node = candidate.Node
		}
	}
	return candidates
}

func intersectCandidates(candidates []Candidate, existingIDs []string) []Candidate {
	wanted := make(map[string]struct{}, len(existingIDs))
	for _, id := range existingIDs {
		wanted[id] = struct{}{}
	}
	result := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if _, exists := wanted[candidate.Node.ID]; exists {
			result = append(result, candidate)
		}
	}
	return result
}

func containsCandidateIDs(candidates []Candidate, ids []string) bool {
	contained := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		contained[candidate.Node.ID] = struct{}{}
	}
	for _, id := range ids {
		if _, exists := contained[id]; !exists {
			return false
		}
	}
	return true
}

func candidateIDsEqual(candidates []Candidate, ids []string) bool {
	if len(candidates) != len(ids) {
		return false
	}
	for index, candidate := range candidates {
		if candidate.Node.ID != ids[index] {
			return false
		}
	}
	return true
}
