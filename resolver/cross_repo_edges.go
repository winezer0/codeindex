package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// DetectCrossRepoEdges 是跨仓库边层（M3）的全图物化趟。它遍历每一条已解析的
// calls / implements / extends 边，当 From 节点与 To 节点分属两个不同仓库时，
// 发出一条匹配 cross_repo_* 类型的平行边，并在基础边上置 Edge.CrossRepo，使
// 布尔标记与专用类型永不一致。
//
// 本趟为全量重算且幂等：graph.AddEdge 按 edgeKey 去重，因此重新发出一条未变的
// 平行边是空操作。它也对增量安全——graph.EvictFile 会双向移除一个节点的边，因此
// 当任一端点所在文件被重索引时，陈旧的平行边在本趟重跑前已被移除。平行
// cross_repo_* 边本身会被跳过（CrossRepoKindFor 只映射这三种基础类型），因此
// 本趟绝不会以自身输出为输入。
//
// 在每个 resolver 的“settle”点运行：CrossRepoResolver.ResolveAll /
// ResolveForRepo 的尾部（刚由边界解析器抬升的跨仓库 calls）以及索引器的
// RunGlobalGraphPasses 内部（刚由 InferImplements / InferOverrides 产出的跨仓库
// implements / extends）。
//
// 返回本次趟发现的跨仓库关系数——即它运行后（经图去重后）存在的平行边数。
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
		// Keep the bool flag on the base edge consistent with the
		// dedicated kind — existing consumers (smart_context's
		// cross_repo_dependencies, the Cypher / GraphML exporters) read
		// Edge.CrossRepo, and structurally-resolved cross-repo edges
		// would otherwise carry the parallel kind without the flag.
		e.CrossRepo = true
		g.AddEdge(&basetypes.Edge{
			From:            e.From,
			To:              e.To,
			Kind:            crKind,
			FilePath:        e.FilePath,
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

// crossRepoCandidates returns every edge whose Kind has a parallel
// cross_repo_* kind AND whose endpoints carry two distinct, non-empty
// RepoPrefix values. Routed through the storage layer's
// CrossRepoCandidates capability when the backend implements it (one
// query — a join with the kind + repo-prefix filters in WHERE); falls
// back to the AllEdges + per-edge GetNode walk otherwise.
//
// The base-kind set is derived from graph.CrossRepoKindFor by
// iterating the in-process registry — the disk backend uses the same
// kind list verbatim so single-repo graphs return no rows without a
// whole-table scan.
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
		if from.RepoPrefix == "" || to.RepoPrefix == "" {
			continue
		}
		if from.RepoPrefix == to.RepoPrefix {
			continue
		}
		out = append(out, graph_store.CrossRepoCandidateRow{
			Edge:     e,
			FromRepo: from.RepoPrefix,
			ToRepo:   to.RepoPrefix,
		})
	}
	return out
}
