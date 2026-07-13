package crossrepo

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// DetectCrossRepoEdges 是跨仓库边层（M3）的全图物化趟。遍历每一条已解析的
// calls / implements / extends 边，当 From 与 To 分属不同仓库时，发出一条
// cross_repo_* 平行边并置 Edge.CrossRepo。
//
// 全量重算且幂等：graph.AddEdge 按 edgeKey 去重。
//
// 返回本次趟发现的跨仓库关系数。
func DetectCrossRepoEdges(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	emitted := 0
	for _, row := range crossRepoCandidates(g) {
		e := row.Edge
		if e == nil {
			continue
		}
		crKind, ok := basetypes.CrossRepoKindFor(e.Kind)
		if !ok {
			continue
		}
		e.CrossRepo = true
		g.AddEdge(&basetypes.Edge{
			From:            e.From,
			To:              e.To,
			Kind:            crKind,
			SourceFile:      e.SourceFile,
			Line:            e.Line,
			Confidence:      e.Confidence,
			ConfidenceLabel: e.ConfidenceLabel,
			Origin:          e.Origin,
			CrossRepo:       true,
			Meta: map[string]any{
				"base_kind":   string(e.Kind),
				"source_repo": row.FromRepo,
				"target_repo": row.ToRepo,
			},
		})
		emitted++
	}
	return emitted
}

// crossRepoCandidates 返回所有 Kind 存在 cross_repo_* 平行类型且端点携带两个不同、
// 非空 PkgName 的边。
func crossRepoCandidates(g graph_store.Store) []graph_store.CrossRepoCandidateRow {
	baseKinds := basetypes.BaseKindsForCrossRepo()
	if cap, ok := g.(graph_store.CrossRepoCandidates); ok {
		return cap.CrossRepoCandidates(baseKinds)
	}
	if len(baseKinds) == 0 {
		return nil
	}
	kset := make(map[basetypes.EdgeKind]struct{}, len(baseKinds))
	for _, k := range baseKinds {
		kset[k] = struct{}{}
	}
	var out []graph_store.CrossRepoCandidateRow
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		if _, ok := kset[e.Kind]; !ok {
			continue
		}
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		if from.PkgName == "" || to.PkgName == "" {
			continue
		}
		if from.PkgName == to.PkgName {
			continue
		}
		out = append(out, graph_store.CrossRepoCandidateRow{
			Edge:     e,
			FromRepo: from.PkgName,
			ToRepo:   to.PkgName,
		})
	}
	return out
}
