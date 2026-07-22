package resolver

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// annotateCandidateMeta records candidate set metadata for low-confidence candidate resolution.
func annotateCandidateMeta(e *basetypes.Edge, candidates []*basetypes.Node, source string) {
	if e == nil {
		return
	}
	ids := candidateIDs(candidates)
	if len(ids) < 2 {
		return
	}
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	e.Meta[basetypes.MetaCandidateCount] = len(ids)
	e.Meta[basetypes.MetaCandidateIDs] = ids
	e.Meta[basetypes.MetaCandidateSource] = source
	e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
}

// clearResolvedParserMeta clears stale parser resolver markers after exact resolution.
func clearResolvedParserMeta(e *basetypes.Edge) {
	if e == nil || e.Origin != basetypes.OriginASTResolved || e.Meta == nil {
		return
	}
	if e.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonCrossFileOrDynamic {
		return
	}
	delete(e.Meta, basetypes.MetaResolverReason)
	if e.Meta[basetypes.MetaResolverScope] == basetypes.ResolverScopeCodeIndex {
		delete(e.Meta, basetypes.MetaResolverScope)
	}
}

// clearResolvedParserMetaAll uniformly clears stale parser resolver markers based on final resolution state.
func clearResolvedParserMetaAll(edges []*basetypes.Edge) {
	for _, edge := range edges {
		clearResolvedParserMeta(edge)
	}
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
