package importlink

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// annotateImportCandidates 记录 importlink 多候选兜底元数据。
func annotateImportCandidates(e *basetypes.Edge, candidates []*basetypes.Node, source string) {
	if e == nil {
		return
	}
	ids := importCandidateIDs(candidates)
	if len(ids) < 2 {
		return
	}
	if e.Meta == nil {
		e.Meta = map[string]any{}
	}
	e.Meta[basetypes.MetaCandidateCount] = len(ids)
	e.Meta[basetypes.MetaCandidateIDs] = ids
	e.Meta[basetypes.MetaCandidateSource] = source
	e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
}

// importCandidateIDs 提取去重排序后的候选文件节点 ID。
func importCandidateIDs(candidates []*basetypes.Node) []string {
	seen := map[string]struct{}{}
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
