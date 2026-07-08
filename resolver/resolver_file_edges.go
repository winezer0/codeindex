package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// ResolveFile 解析源自指定文件的未解析边（unresolved edges）。
func (r *Resolver) ResolveFile(filePath string) *ResolveStats {
	r.mu.Lock()
	defer r.mu.Unlock()

	clear := r.buildPassIndexes()
	defer clear()

	stats := &ResolveStats{}
	r.resolveFileLocked(filePath, stats)
	return stats
}

// ResolveFileAndIncoming 在同一把锁、一次构建每趟索引的前提下，运行前向
// （本文件的出向引用）与反向（其他文件对在此定义的符号的引用）两趟解析。
// 每次保存的热路径调用本方法，而不是背靠背调用 ResolveFile +
// ResolveIncomingForFile——后者会在每次保存时重复构建并拆除相同的四份索引。
func (r *Resolver) ResolveFileAndIncoming(filePath string) *ResolveStats {
	r.mu.Lock()
	defer r.mu.Unlock()

	clear := r.buildPassIndexes()
	defer clear()

	stats := &ResolveStats{}
	r.resolveFileLocked(filePath, stats)
	r.resolveIncomingLocked(filePath, stats)
	return stats
}

// ResolveFilesAndIncoming 在同一把锁、一次构建每趟索引、一次运行归因趟的前提下，
// 对一批文件执行前向与反向解析。affected-by 重解析路径使用本方法：若按文件逐个
// 调用 ResolveFileAndIncoming，会为每个文件重建四份趟索引并重跑全图归因扫描，
// 将有界的扇出放大为 N 次全图趟。
func (r *Resolver) ResolveFilesAndIncoming(filePaths []string) *ResolveStats {
	stats := &ResolveStats{}
	if len(filePaths) == 0 {
		return stats
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	clear := r.buildPassIndexes()
	defer clear()

	for _, p := range filePaths {
		r.resolveFileEdgesLocked(p, stats)
		r.resolveIncomingLocked(p, stats)
	}
	r.runFileAttributionPassesLocked()
	return stats
}

// resolveFileLocked is the forward-pass core. Caller holds r.mu and
// has built the per-pass indexes.
func (r *Resolver) resolveFileLocked(filePath string, stats *ResolveStats) {
	r.resolveFileEdgesLocked(filePath, stats)
	r.runFileAttributionPassesLocked()
}

// resolveFileEdgesLocked walks one file's outgoing unresolved edges and
// binds them, without the attribution tail — batch callers run the
// attribution passes once after the whole batch instead of once per
// file. Caller holds r.mu and has built the per-pass indexes.
func (r *Resolver) resolveFileEdgesLocked(filePath string, stats *ResolveStats) {
	// Get all nodes in the file, then check their outgoing edges.
	// Single-threaded path — collect mutations into a batch and flush
	// in one ReindexEdges call after the file's edges are walked, so a
	// per-file ResolveFile pass produces one Tx commit on disk
	// backends instead of one per resolved edge. Resolved edges are
	// also recorded as jobs so the cross-package guard can re-check
	// (and, if needed, revert) the weak-tier ones.
	var jobs []reindexJob
	var reindexBatch []graph_store.EdgeReindex
	nodes := r.graph.GetFileNodes(filePath)
	for _, n := range nodes {
		edges := r.graph.GetOutEdges(n.ID)
		for _, e := range edges {
			if !basetypes.IsUnresolvedTarget(e.To) {
				continue
			}
			oldTo, changed := r.resolveEdge(e, stats)
			if changed {
				reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
				jobs = append(jobs, reindexJob{
					edge:       e,
					oldTo:      oldTo,
					newTo:      e.To,
					kind:       e.Kind,
					confidence: e.Confidence,
					origin:     e.Origin,
				})
			}
		}
	}
	if len(reindexBatch) > 0 {
		r.graph.ReindexEdges(reindexBatch)
	}

	// Cross-package name-match guard — same contract as in ResolveAll.
	if len(jobs) > 0 {
		if closure := r.buildImportClosure(); len(closure) > 0 {
			if guarded := r.guardCrossPackageCallEdges(jobs, closure); guarded > 0 {
				if stats.Resolved >= guarded {
					stats.Resolved -= guarded
				} else {
					stats.Resolved = 0
				}
				stats.Unresolved += guarded
			}
		}
	}

}

// runFileAttributionPassesLocked re-runs the attribution passes that
// ResolveAll runs. The per-file resolve paths handle incremental
// updates — a re-parse of one file emits fresh `unresolved::<name>`
// edges that haven't been seen by these passes yet, so without
// re-running them the incremental graph diverges from a cold re-index
// (caught by TestIncrementalReindex_ConvergesToFullIndex). Each pass is
// idempotent on already-rewritten edges (the `unresolved::` prefix
// check makes a second sweep a no-op). Caller holds r.mu.
func (r *Resolver) runFileAttributionPassesLocked() {
	r.rebindGoMethodReceivers()
	r.bindBareNameScopeRefs()
	r.bindGenericParamRefs()
	r.attributeGoBuiltins()
	r.attributeGoExternalCalls()
}

// ResolveIncomingForFile 是 ResolveFile 的反向操作：它不解析本文件自身的出向引用，
// 而是绑定其他文件中引用了本文件内（重新）定义符号的待处理 `unresolved::<Name>`
// 边。当一个定义被新增或重新索引后，别处的调用方仍指向未解析桩——要么是其自身
// 提取时发出的，要么是本文件先前具体节点被驱逐后由 restubIncomingRefs 重建的。
// 本方法以本文件的符号名为范围重新绑定这些边，因此开销是 O(对这些名字的引用数)，
// 而非一次全图 ResolveAll。它使用与 ResolveFile 相同的可达性 / import 闸门
// （经由 resolveEdge），因此歧义名字的绑定行为一致，不安全的匹配仍保持待处理，
// 留待周期性的 ResolveAll 解决。
func (r *Resolver) ResolveIncomingForFile(filePath string) *ResolveStats {
	r.mu.Lock()
	defer r.mu.Unlock()

	clear := r.buildPassIndexes()
	defer clear()

	stats := &ResolveStats{}
	r.resolveIncomingLocked(filePath, stats)
	return stats
}
