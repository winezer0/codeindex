package resolver

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"go.uber.org/zap"
)

// CrossRepoStats 记录一次跨仓库解析趟的计数。
type CrossRepoStats struct {
	Resolved       int            `json:"resolved"`
	Unresolved     int            `json:"unresolved"`
	CrossRepoEdges int            `json:"cross_repo_edges"`
	ByRepo         map[string]int `json:"by_repo"`
}

// CrossWorkspaceDepRule 命名一条从源工作区到另一个工作区的允许依赖。
// 它镜像 config.CrossWorkspaceDep，但定义在此处是为了让 resolver 不必导入
// internal/config（在将来通过 manager.go 接通 workspace 管道时避免循环依赖）。
type CrossWorkspaceDepRule struct {
	// Workspace is the *target* workspace slug — the workspace whose
	// nodes are eligible to be referenced from the source workspace.
	Workspace string
	// Modules is the list of import-path prefixes that the source
	// workspace is allowed to follow into the target. Iteration 1
	// only supports prefix-style matches (longest prefix wins).
	Modules []string
}

// CrossWorkspaceDepLookup 返回某个源工作区已声明的跨工作区依赖列表。
// 空 / nil 结果表示该源工作区没有已声明的跨工作区依赖，因此 resolver 必须
// 保持跨工作区候选为不可用。
type CrossWorkspaceDepLookup func(sourceWorkspaceID string) []CrossWorkspaceDepRule

// CrossRepoResolver 跨仓库边界解析未解析的边。
//
// dirIndex / lastDirIndex 是仅在某次 Resolve* 趟期间填充的临时映射——它们让
// resolveImport 能按目录以 O(1) 查找候选文件节点，而无需扫描全图（每条 import 边
// O(N)，总计 O(N×M)）。映射在趟之间为 nil，因此空闲时不付出内存代价。
//
// mu 是与基于同一 Graph 构建的每个 Resolver 共享的全图 resolver 锁。仅对
// CrossRepoResolver 私有并不够：MultiWatcher.forwardEvents 调用 ResolveForRepo，
// 而每个 per-repo Watcher 的 debounce 计时器并发调用 Resolver.ResolveFile，两条
// 路径都会迭代 graph.AllEdges() / AllNodes() 并就地修改 Edge.To。共享
// g.ResolveMutex() 使两类 resolver 针对同一张图串行。
//
// crossWorkspaceLookup 是工作区边界检查。空（nil）表示 resolver 处于 legacy 模式：
// 跨仓库 / 跨工作区候选如同不存在边界一样解析——供尚未接通 config 的调用方使用。
// 当被设置时，WorkspaceID 与调用方不同的候选，仅在源工作区通过
// `cross_workspace_deps` 声明了目标工作区、且（对 import 边而言）import 路径具有
// 已声明模块前缀时，才被接受。
type CrossRepoResolver struct {
	graph graph_store.Store
	// nodeByID / nodesByName: per-pass batched lookup cache, the
	// cross-repo mirror of the fields on Resolver (resolver.go).
	// Populated by warmLookupCache before the per-edge fan-out and
	// cleared on return; cachedGetNode / cachedFindNodesByName consult
	// them first. Without it the cross-repo pass fires one
	// GetNode/FindNodesByName query per pending edge — across 200k+
	// unresolved edges that is a warmup hang on disk backends.
	logger          *zap.Logger
	nodeByID        map[string]*basetypes.Node
	nodesByName     map[string][]*basetypes.Node
	nodesByNameRepo map[string]map[string][]*basetypes.Node
	nodesByQualName map[string]*basetypes.Node
	dirIndex        map[string][]*basetypes.Node
	lastDirIndex    map[string][]*basetypes.Node
	// reachableReposByFile maps a caller file's ID to the set of repo
	// prefixes that file imports (derived from resolved EdgeImports
	// edges). It is the import-reachability evidence gate: a name-only
	// cross-repo function/method/type candidate is eligible only when
	// the caller's file actually imports the candidate's repo. Without
	// it, `FindNodesByName` spanning a multi-repo graph resolves short
	// common names (`len`, `string`, `Language`, `set`) to whichever
	// repo sorts first — the name-collision false positives the analyzer
	// surfaced. Built once per Resolve* pass, torn down after.
	reachableReposByFile map[string]map[string]struct{}
	// depModuleIndex bridges Go imports to dep::<module> contract
	// nodes from the caller's go.mod. Same shape and rationale as
	// the field of the same name on Resolver — see resolver.go for
	// the full doc. Cross-repo always scopes by callerRepo, so a
	// dep declared by repo A's go.mod never satisfies an import in
	// repo B even if the module path matches.
	depModuleIndex       map[string][]depModuleEntry
	mu                   *sync.Mutex
	crossWorkspaceLookup CrossWorkspaceDepLookup
	// npmAlias rewrites a JS/TS import specifier that matches an
	// npm-alias dependency key in the importing file's nearest-
	// ancestor package.json. Same contract as the field of the
	// same name on Resolver — see npm_alias.go.
	npmAlias NpmAliasResolver
	// workspaceMembers maps a file path to the package-manager
	// workspace it belongs to, used to prefer a same-workspace
	// candidate on a same-named import collision. Same contract as
	// the field of the same name on Resolver — see
	// workspace_membership.go.
	workspaceMembers WorkspaceMembership

	// Cross-daemon proxy-edge minting (off by default). When edgesEnabled
	// and prober != nil, a function call that local resolution leaves
	// unresolved is, as a last resort, stitched to a proxy node standing
	// in for a symbol a remote daemon owns — but only on positive remote
	// evidence (a find_declaration hit AND a non-empty import hint).
	edgesEnabled bool
	prober       RemoteDeclarationProber
	proxyBudget  int
}

// NewCrossRepo 为给定的图创建 CrossRepoResolver。
func NewCrossRepo(g graph_store.Store) *CrossRepoResolver {
	return &CrossRepoResolver{graph: g, mu: g.ResolveMutex(), logger: zap.NewNop()}
}

// SetLogger 挂载日志器，使 ResolveAll 输出趟进度（Resolver.SetLogger 的跨仓库
// 对应版本）。传入 nil 会被替换为 no-op。
func (cr *CrossRepoResolver) SetLogger(l *zap.Logger) {
	if l == nil {
		l = zap.NewNop()
	}
	cr.logger = l
}

// SetCrossWorkspaceDepLookup 接通边界规则。调用之后，resolver 将拒绝那些未被
// 源工作区 `cross_workspace_deps` 显式声明覆盖的跨工作区候选。legacy 图（两侧均
// 无 WorkspaceID）仍可正常工作——当 From 与 To 都带空 workspace slug 时，边界
// 检查平凡通过。
func (cr *CrossRepoResolver) SetCrossWorkspaceDepLookup(lookup CrossWorkspaceDepLookup) {
	cr.crossWorkspaceLookup = lookup
}

// callerWorkspaceID returns the workspace slug for the From-side of
// an edge. Falls back to RepoPrefix to match Contract.Effective-
// Workspace's "missing → repo-name" rule.
func (cr *CrossRepoResolver) callerWorkspaceID(e *basetypes.Edge) string {
	from := cr.cachedGetNode(e.From)
	if from == nil {
		return ""
	}
	if from.WorkspaceID != "" {
		return from.WorkspaceID
	}
	return from.RepoPrefix
}

// ResolveAll 解析图中所有未解析的边：先尝试同仓库匹配，再进行跨仓库搜索。
// 对跨仓库匹配，将 Edge.CrossRepo 置为 true。
func (cr *CrossRepoResolver) ResolveAll() *CrossRepoStats {
	cr.mu.Lock()
	defer cr.mu.Unlock()

	cr.buildDirIndexes()
	defer cr.clearDirIndexes()
	cr.buildDepModuleIndex()
	defer cr.clearDepModuleIndex()
	cr.buildReachableReposIndex()
	defer cr.clearReachableReposIndex()

	stats := &CrossRepoStats{ByRepo: make(map[string]int)}

	// Predicate-shaped read: disk backends only enumerate the
	// "unresolved::*" slice (the only one this pass mutates). Batch
	// mutations to commit in chunks at the end.
	// Materialise the pending slice once so warmLookupCache can batch
	// the per-edge GetNode / FindNodesByName the cascade would otherwise
	// fire serially (the cross-repo warmup storm on disk backends).
	var pending []*basetypes.Edge
	for e := range cr.graph.EdgesWithUnresolvedTarget() {
		pending = append(pending, e)
	}
	cr.warmLookupCache(pending)
	defer cr.clearLookupCache()

	passStart := time.Now()
	cr.logger.Info("cross-repo resolve: pass start", zap.Int("pending", len(pending)))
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
				cr.logger.Info("cross-repo resolve: compute progress",
					zap.Int64("processed", processed.Load()),
					zap.Int("pending", len(pending)),
					zap.Duration("elapsed", time.Since(passStart)))
			}
		}
	}()

	// Resolve concurrently across NumCPU workers, mirroring the master
	// Resolver's pool. Each edge is touched by exactly one worker (disjoint
	// chunks); the per-pass caches/indexes are read-only here; each worker
	// accumulates into its OWN batch + stats — so no shared mutable state is
	// written concurrently. Batches are concatenated and applied once after
	// the barrier (cr never reindexes per-edge mid-loop, so unlike the
	// master pool no edge clone is needed); stats are summed.
	workers := runtime.NumCPU()
	// Clamp to the work count BEFORE flooring at 1: an empty pending slice
	// must leave workers >= 1 so the chunk division below can't divide by
	// zero. With workers == 1 and len(pending) == 0 the chunk is 0 and every
	// worker's [start,end) is empty, so the pass is a correct no-op.
	if workers > len(pending) {
		workers = len(pending)
	}
	if workers < 1 {
		workers = 1
	}
	perWorkerBatch := make([][]graph_store.EdgeReindex, workers)
	perWorkerStats := make([]*CrossRepoStats, workers)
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
			ws := &CrossRepoStats{ByRepo: make(map[string]int)}
			var batch []graph_store.EdgeReindex
			for _, e := range slice {
				cr.resolveEdge(e, ws, &batch)
				processed.Add(1)
			}
			perWorkerStats[idx] = ws
			perWorkerBatch[idx] = batch
		}(w, pending[start:end])
	}
	wg.Wait()
	close(progressDone)

	var reindexBatch []graph_store.EdgeReindex
	for i := range perWorkerBatch {
		reindexBatch = append(reindexBatch, perWorkerBatch[i]...)
	}
	for _, ws := range perWorkerStats {
		if ws == nil {
			continue
		}
		stats.Resolved += ws.Resolved
		stats.Unresolved += ws.Unresolved
		stats.CrossRepoEdges += ws.CrossRepoEdges
		for repo, n := range ws.ByRepo {
			stats.ByRepo[repo] += n
		}
	}
	cr.logger.Info("cross-repo resolve: compute done",
		zap.Int("pending", len(pending)),
		zap.Int("reindex_batch", len(reindexBatch)),
		zap.Int("workers", workers),
		zap.Duration("elapsed", time.Since(passStart)))
	if len(reindexBatch) > 0 {
		applyStart := time.Now()
		cr.graph.ReindexEdges(reindexBatch)
		cr.logger.Info("cross-repo resolve: apply done",
			zap.Int("edges", len(reindexBatch)),
			zap.Duration("elapsed", time.Since(applyStart)))
	}
	// Materialise the cross_repo_* edge layer over the freshly lifted
	// calls / implements / extends edges.
	DetectCrossRepoEdges(cr.graph)
	return stats
}

// ResolveForRepo 仅解析源自指定仓库内节点的未解析边。
func (cr *CrossRepoResolver) ResolveForRepo(repoPrefix string) *CrossRepoStats {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	// One backend query for every out-edge from this repo's nodes,
	// instead of GetRepoNodes followed by GetOutEdges per node. On
	// disk backends (SQLite, DuckDB) the per-node loop
	// was O(repo_nodes) round-trips per pass — single-digit minutes
	// of warmup on a multi-repo workspace where this method runs
	// once per tracked repo.
	return cr.resolveScopedLocked(cr.graph.GetRepoEdges(repoPrefix))
}

// ResolveForFile 是 watcher 的快速路径：它只重新解析变更文件的出向边，而非整个
// 仓库。watcher 在每次单文件保存后触发，旧的 ResolveForRepo 路径会在每次按键保存
// 时物化该仓库的完整边集（数十万条边，每条都带其 meta blob）——这是每次编辑占主导
// 的分配洪峰，也是小常驻池上“buffer pool is full”崩溃的原因。把范围限定到变更文件
// 的边，可将其转化为一次 GetFileNodes 查找加一次批量 GetOutEdgesByNodeIDs，
// 开销受文件大小约束。
//
// relPath 必须是仓库相对的图键——调用方需先通过 Indexer.RelKey 把绝对 watcher
// 路径转换过来。匹配不到任何节点的路径是一次空操作。
//
// 范围说明：本方法解析的是变更文件所拥有的边。本文件中新增的定义若能解析其他文件
// 待处理的未解析边（入向解析），此处不会重新检查——该情形罕见，在引用文件下次被
// 触碰时自愈，并会被周期性的全量 ResolveAll 清理。warmup / 全局重算仍使用
// ResolveForRepo。
func (cr *CrossRepoResolver) ResolveForFile(repoPrefix, relPath string) *CrossRepoStats {
	cr.mu.Lock()
	defer cr.mu.Unlock()
	nodes := cr.graph.GetFileNodes(relPath)
	if len(nodes) == 0 {
		return &CrossRepoStats{ByRepo: make(map[string]int)}
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil {
			ids = append(ids, n.ID)
		}
	}
	var edges []*basetypes.Edge
	for _, es := range cr.graph.GetOutEdgesByNodeIDs(ids) {
		edges = append(edges, es...)
	}
	return cr.resolveScopedLocked(edges)
}

// resolveScopedLocked lifts every unresolved target among edges to its
// real cross-repo node, then materialises the cross_repo_* parallel-edge
// layer. Shared by ResolveForRepo (whole-repo edge set) and
// ResolveForFile (one changed file's out-edges). Caller holds cr.mu.
func (cr *CrossRepoResolver) resolveScopedLocked(edges []*basetypes.Edge) *CrossRepoStats {
	cr.buildDirIndexes()
	defer cr.clearDirIndexes()
	cr.buildDepModuleIndex()
	defer cr.clearDepModuleIndex()
	cr.buildReachableReposIndex()
	defer cr.clearReachableReposIndex()

	stats := &CrossRepoStats{ByRepo: make(map[string]int)}
	var reindexBatch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil || !strings.HasPrefix(e.To, unresolvedPrefix) {
			continue
		}
		cr.resolveEdge(e, stats, &reindexBatch)
	}
	if len(reindexBatch) > 0 {
		cr.graph.ReindexEdges(reindexBatch)
	}
	// Materialise the cross_repo_* edge layer. The pass is graph-wide
	// (cheap relative to a resolve pass) so an edge into repoPrefix
	// from another repo — lifted when that other repo was resolved —
	// also picks up its parallel edge once repoPrefix's nodes exist.
	DetectCrossRepoEdges(cr.graph)
	return stats
}
