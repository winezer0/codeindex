package resolver

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"go.uber.org/zap"
)

// ResolveAll 解析图中所有未解析的边。
//
// 边解析被划分到 runtime.NumCPU() 个 worker 上。每个 worker 迭代一个不相交的切片
// 并调用 resolveEdge，该方法：
//
//   - 只修改自身的 e.To 字段（按边所有权，worker 之间无写-写竞态），
//   - 通过带分片 RLock 的 Find/Get 方法读取图状态（并发安全），
//   - 调用 graph.ReindexEdge，它对三个特定分片（e.From、oldTo、newTo）加写锁——
//     worker 之间的并发只在分片冲突时串行，而非全局串行。
//
// 统计按 worker 聚合并在末尾求和，以避免 `Resolved++` 等操作的竞态。r.mu 串行化
// 相互之间的 ResolveAll 调用；本函数内部不再获取该锁。
func (r *Resolver) ResolveAll() *ResolveStats {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.buildDirIndexes()
	defer r.clearDirIndexes()
	r.buildDepModuleIndex()
	defer r.clearDepModuleIndex()
	r.buildProvidesForIndex()
	defer r.clearProvidesForIndex()
	r.buildReachabilityIndex()
	defer r.clearReachabilityIndex()
	defer r.clearLSPIndex()

	// Backend-delegated resolution: when the store implements
	// graph.BackendResolver, drain the bulk-tractable subset of the
	// resolver's work via a sequence of queries that run
	// inside the backend engine. ON BY DEFAULT — opt out with
	// GORTEX_BACKEND_RESOLVER=0 (see backendResolverEnabled). ResolveAllBulk
	// chains the per-rule methods (SameFile → SamePackage → ImportAware → …)
	// in precision-descending order, so higher-precision rules bind first
	// and unique-name fallback only resolves what nothing more specific
	// covered.
	//
	// This is the disk-only / large-repo path: without it the Go worker
	// pool's ~100k+ per-edge round trips dominate wall time. The bulk pass
	// drains the name-equality-tractable edges in-engine before the Go pool
	// runs on whatever's left. Errors are non-fatal — the Go resolver
	// re-runs on the remainder.
	if backendResolverEnabled() {
		if br, ok := r.graph.(graph_store.BackendResolver); ok {
			bulkStart := time.Now()
			n, err := br.ResolveAllBulk()
			r.logger.Info("resolver: backend bulk pass",
				zap.Int("resolved", n),
				zap.Duration("elapsed", time.Since(bulkStart)),
				zap.Error(err))
		}
	}

	// Use the predicate-shaped Store method so disk backends scan
	// only the contiguous "unresolved::*" slice instead of pulling
	// the whole edges table back to the client and filtering in Go.
	// In-memory keeps the same cost as the old AllEdges()+prefix-check
	// loop.
	var pending []*basetypes.Edge
	for e := range r.graph.EdgesWithUnresolvedTarget() {
		pending = append(pending, e)
	}
	if len(pending) == 0 {
		return &ResolveStats{}
	}

	passStart := time.Now()
	r.logger.Info("resolver: pass start",
		zap.Int("pending", len(pending)),
		zap.Bool("backend_bulk", backendResolverEnabled()))
	var processed atomic.Int64
	progressDone := make(chan struct{})
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-progressDone:
				return
			case <-t.C:
				r.logger.Info("resolver: compute progress",
					zap.Int64("processed", processed.Load()),
					zap.Int("pending", len(pending)),
					zap.Duration("elapsed", time.Since(passStart)))
			}
		}
	}()

	// Pre-warm the per-pass lookup cache. The resolver workers below
	// will call store.GetNode for endpoints and store.FindNodesByName
	// for resolution candidates — across 10-30k pending edges that's
	// 100k+ individual queries on a disk backend
	// (hundreds of seconds wall time). Collecting the
	// IDs / names upfront and batch-loading them collapses those
	// queries to ~10 chunked SELECT IN statements. Cleared on return
	// via defer so callers outside ResolveAll see the empty caches and
	// fall through to the underlying store on every lookup.
	r.warmLookupCache(pending)
	defer r.clearLookupCache()

	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if workers > len(pending) {
		workers = len(pending)
	}

	perWorkerStats := make([]ResolveStats, workers)
	perWorkerJobs := make([][]reindexJob, workers)
	var wg sync.WaitGroup
	chunk := (len(pending) + workers - 1) / workers
	for w := 0; w < workers; w++ {
		start := w * chunk
		end := start + chunk
		if end > len(pending) {
			end = len(pending)
		}
		if start >= end {
			continue
		}
		wg.Add(1)
		go func(idx int, slice []*basetypes.Edge) {
			defer wg.Done()
			ws := &perWorkerStats[idx]
			// Pre-size the jobs slice to the worker's chunk; over-
			// allocates by ~5% (only resolved/external edges produce
			// a job), but a few KB of headroom beats the growth
			// amortisation cost across millions of edges.
			jobs := make([]reindexJob, 0, len(slice))
			for _, e := range slice {
				clone := cloneEdgeForResolve(e)
				oldTo, changed := r.resolveEdge(clone, ws)
				processed.Add(1)
				if changed {
					jobs = append(jobs, reindexJob{
						edge:       e,
						oldTo:      oldTo,
						newTo:      clone.To,
						kind:       clone.Kind,
						crossRepo:  clone.CrossRepo,
						confidence: clone.Confidence,
						origin:     clone.Origin,
						meta:       clone.Meta,
					})
				}
				// Return the clone shell to the pool. The Meta map (if
				// any) is owned by the reindexJob now and lives on; the
				// Edge struct itself is per-iteration garbage and is
				// the part worth recycling.
				releaseResolverClone(clone)
			}
			perWorkerJobs[idx] = jobs
		}(w, pending[start:end])
	}
	wg.Wait()
	close(progressDone)
	computeElapsed := time.Since(passStart)

	// Apply mutations + ReindexEdge serially. Mutating e.To inside
	// a worker would race with the bucket-maintenance reads inside
	// every other worker's ReindexEdge — keyOf(swappedEdge) reads
	// swappedEdge.To, which a neighbouring worker might be writing.
	// Running both phases serially after the worker barrier removes
	// the race entirely; it costs ~5% of resolver wall time on a
	// 12k-edge vscode pass and buys a clean -race run plus simpler
	// reasoning.
	// Collect every mutation across all workers into one slice and hand
	// the whole batch to ReindexEdges. Disk-backed stores commit per
	// chunk inside the implementation; the in-memory store loops
	// through the existing per-edge code. Per-edge ReindexEdge was the
	// resolver's bottleneck against bbolt (10k+ ACID round-trips); the
	// batch form folds it to ≤(N/5000) commits without changing any
	// observable semantics.
	totalJobs := 0
	for i := range perWorkerJobs {
		totalJobs += len(perWorkerJobs[i])
	}
	reindexBatch := make([]graph_store.EdgeReindex, 0, totalJobs)
	for i := range perWorkerJobs {
		for _, j := range perWorkerJobs[i] {
			j.edge.To = j.newTo
			j.edge.Kind = j.kind
			j.edge.CrossRepo = j.crossRepo
			j.edge.Confidence = j.confidence
			j.edge.Origin = j.origin
			j.edge.Meta = j.meta
			reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: j.edge, OldTo: j.oldTo})
		}
	}
	r.logger.Info("resolver: compute done",
		zap.Int("pending", len(pending)),
		zap.Int("reindex_batch", len(reindexBatch)),
		zap.Duration("elapsed", computeElapsed))
	applyStart := time.Now()
	r.graph.ReindexEdges(reindexBatch)
	r.logger.Info("resolver: apply done",
		zap.Int("edges", len(reindexBatch)),
		zap.Duration("elapsed", time.Since(applyStart)))

	// Cross-package name-match guard. The heuristic fallbacks above can
	// resolve a call by name alone to a candidate in a package the
	// caller never imports. Now that every EdgeImports edge in this pass
	// is resolved, re-check each weak-tier call edge against the import
	// closure and revert the ones whose target is unreachable. The
	// closure is built once and shared; each job still carries its
	// pre-resolution target so a reverted edge is restored exactly.
	guarded := 0
	if closure := r.buildImportClosure(); len(closure) > 0 {
		for i := range perWorkerJobs {
			guarded += r.guardCrossPackageCallEdges(perWorkerJobs[i], closure)
		}
	}

	// Rebind cross-file Go method receivers onto the canonical type
	// node ID. The Go extractor builds the EdgeMemberOf target as
	// `<methodfile>::TypeName` because it parses one file at a time;
	// methods declared in files other than the type's defining file
	// point at a phantom ID until this pass collapses them onto the
	// real `<typefile>::TypeName` node. See rebindGoMethodReceivers
	// for the full rationale (InferImplements + find_implementations
	// + class_hierarchy correctness all ride on this).
	r.rebindGoMethodReceivers()

	// Scope-aware bare-name binding. Walks `unresolved::<name>` edges
	// whose source is inside a function and rewrites them onto the
	// matching KindLocal / KindParam node when exactly one in-scope
	// binding wins under the Go shadowing rules. Without this pass
	// the worker-pool fallback would scan FindNodesByName(name)
	// across the whole graph and fall through to `unresolved::*` for
	// every common identifier (err / data / src / ...). The bind
	// uses #77's KindLocal nodes — pre-#77 there was nothing to
	// bind to.
	r.bindBareNameScopeRefs()

	// Bind in-body references to a function's own generic type
	// parameters (`var x T`, `func F[T any]() T { ... }`) onto the
	// pre-existing KindGenericParam nodes — without this pass they
	// stayed as `unresolved::T` even though the parser had already
	// materialised the tparam node.
	r.bindGenericParamRefs()

	// Attribute Go language intrinsics (append / len / make / string
	// / int / ...) to canonical `builtin::go::*` IDs and materialise
	// one KindBuiltin node per unique builtin. Eliminates ~50k of
	// the bare-name `unresolved::*` population on a Go-heavy
	// codebase and turns the analytics queries that need these
	// targets (`find_usages(builtin::go::type::float64)` for
	// type-drift other) into one-hop lookups.
	r.attributeGoBuiltins()

	// Materialise stdlib / dep / external call targets as
	// KindFunction nodes with KindModule parents so cross-package
	// queries (`find_usages(stdlib::fmt::Sprintf)`,
	// `get_callers(dep::github.com/stretchr/testify/assert::True)`,
	// "what's our usage surface on encoding/json") become one-hop
	// lookups. Must run AFTER resolveExtern (which classifies
	// `unresolved::extern::*` into the stdlib/dep/external buckets)
	// so we materialise the post-classification state, not the
	// pre-classification shape.
	r.attributeGoExternalCalls()

	// Relative-import resolution for Python and Dart files. Runs
	// before module attribution so internal-target stems never get
	// mis-mapped to a phantom pypi/pub package.
	r.resolveRelativeImports()

	// Module attribution for ecosystems without a CGO type-checker
	// path (Python, Dart, …). Runs serially on the post-resolution
	// graph so it sees the final `external::*` set after the
	// dep-module bridge has had its chance.
	r.attributeNonGoModuleImports()

	total := &ResolveStats{}
	for i := range perWorkerStats {
		total.Resolved += perWorkerStats[i].Resolved
		total.Unresolved += perWorkerStats[i].Unresolved
		total.External += perWorkerStats[i].External
	}
	// A guarded edge was counted as resolved by the fallback that
	// produced it; reverting it moves the tally back to unresolved.
	if guarded > 0 {
		if total.Resolved >= guarded {
			total.Resolved -= guarded
		} else {
			total.Resolved = 0
		}
		total.Unresolved += guarded
	}
	return total
}
