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

// RunFileAttributionPasses re-runs the attribution passes that the old
// resolver's ResolveAll ran after file-edge resolution. The per-file
// resolve paths handle incremental updates — a re-parse of one file
// emits fresh `UNRS::<name>` edges that haven't been seen by these
// passes yet, so without re-running them the incremental graph diverges
// from a cold re-index.
//
// Each pass is idempotent on already-rewritten edges (the `UNRS::`
// prefix check makes a second sweep a no-op).
//
// Returns total edges rewritten across all passes.
func RunFileAttributionPasses(g graph_store.Store) int {
	total := 0
	total += ResolveMethodCallRebind(g)
	total += BindBareNameScopeRefs(g)
	total += AttributeGoBuiltins(g)
	total += AttributeGoExternalCalls(g)
	return total
}

// WalkFileUnresolvedEdges iterates over every unresolved outgoing edge
// in a file and calls fn for each. fn receives the edge pointer and its
// old (pre-resolution) target string. fn should return true to signal
// the edge was resolved, which the caller should batch into a
// ReindexEdges call.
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
