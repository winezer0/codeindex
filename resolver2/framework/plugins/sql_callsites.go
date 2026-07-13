package plugins

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// sqlCallsiteVia marks the placeholder call edge a JS/TS/Python SQL
// function call site emits (mirrors languages.sqlCallsiteVia).
const sqlCallsiteVia = basetypes.ViaSQLCallsite

// sqlCallPrefix is the placeholder namespace for an unresolved SQL
// function call (`UNRS::sqlfn::<name>`).
const sqlCallPrefix = unresolvedPrefix + "sqlfn::"

// SQLCallsites 是 framework-dispatch 合成器，它把跨语言的 SQL 函数调用点
// （Supabase/PostgREST `.rpc('fn')`、SQLAlchemy `func.fn()`）链接到其调用的
// SQL `CREATE FUNCTION` 节点。各语言抽取器向 `UNRS::sqlfn::<name>` 发出
// 一条占位 EdgeCalls，携带 Meta[basetypes.MetaVia]=basetypes.ViaSQLCallsite；本 pass 将其落到该名称唯一
// 的 SQL KindFunction 节点上。
//
// 全量重算且幂等：目标从边的 sql_function meta 重新计算，故对任一侧重建索引会
// 重新落地或重新孤立该边。graph.ReindexEdges 保持邻接桶一致。歧义名（两个 SQL
// 函数）保留在占位符上。
//
// 返回落到 SQL 函数上的调用边数量。
var SQLCallsites core.Resolver = core.NewNamedResolver(
	synth.SynthSQLCallsite,
	core.ResolverFunc(resolveSQLCallsites),
)

// resolveSQLCallsites runs the SQL callsite resolution pass over g.
func resolveSQLCallsites(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	sqlFns := map[string][]*basetypes.Node{}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n != nil && n.Language == "sql" && n.Name != "" {
			sqlFns[n.Name] = append(sqlFns[n.Name], n)
		}
	}
	if len(sqlFns) == 0 {
		return 0
	}

	resolved := 0
	var reindex []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Meta == nil {
			continue
		}
		if v, _ := e.Meta[basetypes.MetaVia].(string); v != sqlCallsiteVia {
			continue
		}
		fn, _ := e.Meta["sql_function"].(string)
		if fn == "" {
			continue
		}
		var target *basetypes.Node
		if cands := sqlFns[fn]; len(cands) == 1 {
			target = cands[0]
		}
		want := sqlCallPrefix + fn
		if target != nil {
			want = target.ID
		}
		if e.To == want {
			if target != nil {
				resolved++
			}
			continue
		}
		oldTo := e.To
		e.To = want
		if target != nil {
			e.Origin = basetypes.OriginASTInferred
			e.Confidence = 0.6
			e.ConfidenceLabel = "EXTRACTED"
			synth.Stamp(e, synth.SynthSQLCallsite)
			resolved++
		} else {
			// Re-orphaned (the SQL function disappeared / became ambiguous).
			e.Origin = basetypes.OriginASTInferred
			e.Confidence = 0
			e.ConfidenceLabel = ""
			synth.Unstamp(e)
		}
		reindex = append(reindex, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindex) > 0 {
		g.ReindexEdges(reindex)
	}
	return resolved
}
