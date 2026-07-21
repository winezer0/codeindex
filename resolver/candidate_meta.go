package resolver

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// annotateCandidateMeta 记录低置信候选解析的候选集元数据。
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

// clearResolvedParserMeta 清除精确解析后已失效的 parser resolver 标记。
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

// clearResolvedParserMetaAll 按最终解析状态统一清除过期的 parser resolver 标记。
func clearResolvedParserMetaAll(edges []*basetypes.Edge) {
	for _, edge := range edges {
		clearResolvedParserMeta(edge)
	}
}

// candidateIDs 提取去重排序后的候选节点ID。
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
