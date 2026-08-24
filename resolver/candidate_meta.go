package resolver

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// annotateCandidateMeta records candidate set metadata for low-confidence candidate resolution.
func annotateCandidateMeta(e *basetypes.Edge, candidates []*basetypes.Node, source string) {
	annotateCandidateEvidence(e, candidates, "name_or_path", source, "", "")
}

// annotateCandidateEvidence records weak candidates without changing the edge target.
func annotateCandidateEvidence(e *basetypes.Edge, candidates []*basetypes.Node, matchType, reason, importPath, importedName string) bool {
	if e == nil {
		return false
	}
	ids := candidateIDs(candidates)
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	evidence := make([]basetypes.CandidateEvidence, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || candidate.ID == "" {
			continue
		}
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID:  candidate.ID,
			MatchType:    matchType,
			Reason:       reason,
			ImportPath:   importPath,
			ImportedName: importedName,
		})
	}
	sort.SliceStable(evidence, func(i, j int) bool { return evidence[i].CandidateID < evidence[j].CandidateID })
	e.Meta[basetypes.MetaCandidateCount] = len(ids)
	e.Meta[basetypes.MetaCandidateIDs] = ids
	e.Meta[basetypes.MetaCandidateSource] = reason
	e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
	e.Meta[basetypes.MetaCandidateEvidence] = evidence
	if e.Origin == "" {
		e.Origin = basetypes.OriginTextMatched
	}
	return true
}

// clearResolvedParserMeta clears stale parser resolver markers after exact resolution.
func clearResolvedParserMeta(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	changed := false
	if e.Origin == basetypes.OriginASTInferredFallback && basetypes.IsResolvedTarget(e.To) {
		e.Origin = basetypes.OriginASTInferred
		changed = true
	}
	if e.Meta == nil || basetypes.OriginScore(e.Origin) <= 0.4 {
		return changed
	}
	if e.Meta[basetypes.MetaSpeculative] == true {
		delete(e.Meta, basetypes.MetaSpeculative)
		changed = true
	}
	if (e.Origin == basetypes.OriginASTResolved || e.Origin == basetypes.OriginLSPResolved) &&
		e.Meta[basetypes.MetaResolverReason] == basetypes.ResolverReasonCrossFileOrDynamic {
		delete(e.Meta, basetypes.MetaResolverReason)
		changed = true
	}
	return changed
}

// clearResolvedParserMetaAll clears stale parser markers and returns the changed edges.
func clearResolvedParserMetaAll(edges []*basetypes.Edge) []*basetypes.Edge {
	changed := make([]*basetypes.Edge, 0)
	for _, edge := range edges {
		if clearResolvedParserMeta(edge) {
			changed = append(changed, edge)
		}
	}
	return changed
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
