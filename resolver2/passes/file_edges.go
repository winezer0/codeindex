// Package passes 提供 resolver2 的后处理 pass 插件。
//
// file_edges.go 提供文件级边解析与后处理归因 passes 的编排能力。
// 对应旧 resolver 中 resolveFileEdgesLocked 的后处理归因部分
//（runFileAttributionPassesLocked），各子 pass 已独立迁移到本包。
package passes

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// RunFileAttributionPasses 重新执行旧解析器在 ResolveAll 中文件边解析后运行的归因 pass。
// 每个文件的解析路径处理增量更新 —— 重新解析单个文件会生成新 `UNRS::<name>` 边，
// 这些边尚未被这些 pass 处理过，因此若不重新运行，增量图将与冷重建产生偏差。
//
// 每个 pass 对已重写的边是幂等的（通过 `UNRS::` 前缀检查使第二次扫描成为空操作）。
//
// 返回所有 pass 中重写的边总数。
func RunFileAttributionPasses(g graph_store.Store) int {
	total := 0
	total += ResolveMethodCallRebind(g)
	total += BindBareNameScopeRefs(g)
	total += AttributeGoBuiltins(g)
	total += AttributeGoExternalCalls(g)
	return total
}

// WalkFileUnresolvedEdges 遍历文件中每个未解析的出边，并对每条边调用 fn。
// fn 接收边指针及其旧（解析前）目标字符串。fn 应返回 true 表示边已解析，
// 调用方应将其批量放入 ReindexEdges 调用。
func WalkFileUnresolvedEdges(g graph_store.Store, filePath string, fn func(e *basetypes.Edge, oldTo string) bool) {
	nodes := g.GetFileNodes(filePath)
	for _, n := range nodes {
		edges := g.GetOutEdges(n.ID)
		for _, e := range edges {
			if !repoutils.IsUnresolvedTarget(e.To) {
				continue
			}
			oldTo := e.To
			fn(e, oldTo)
		}
	}
}
