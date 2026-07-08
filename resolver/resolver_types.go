package resolver

import (
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/resolver/core"
	"github.com/winezer0/codeindex/semantic/semtypes"
	"go.uber.org/zap"
)

const unresolvedPrefix = "unresolved::"

// ResolveStats 记录一次解析会话的统计信息。
// 直接复用 core.ResolveStats，消除与 core 包的重复定义。
type ResolveStats = core.ResolveStats

// Resolver 将未解析的边目标解析为实际的图节点 ID。
//
// dirIndex / lastDirIndex 是仅在某次 ResolveAll/ResolveFile 趟期间填充的临时映射，
// 使 resolveImport 能以 O(1) 查找候选文件节点，而无需为每条 import 边扫描全图。
// 在大型仓库（vscode ≈ 150k 节点 / 5k 条 import）上，旧的全量扫描使 ResolveAll
// 成为冷索引的主要开销（9 分钟墙钟中的 8 分钟）。映射在趟之间被清空。
//
// mu 串行化 ResolveAll 与 ResolveFile，因为两者都把重置并重填这些临时映射作为
// 第一步。若无此锁，两个并发的 file-watcher debounce goroutine 在同一个 per-repo
// Indexer 上触发（各自通过 Indexer.IndexFile 调用 Resolver.ResolveFile）会因
// buildDirIndexes 中的“concurrent map writes”导致守护进程崩溃。
type Resolver struct {
	graph        graph_store.Store
	logger       *zap.Logger
	dirIndex     map[string][]*basetypes.Node
	lastDirIndex map[string][]*basetypes.Node
	// providesForIdx maps `provides_for: AbstractName` (from @Module
	// useClass entries) → the set of concrete class names bound to it.
	// Populated once at the start of ResolveAll; consulted in O(1) by
	// resolveMethodCall's DI-binding fallback instead of re-walking
	// graph.AllEdges per call edge. Nil outside a resolution pass and
	// empty-but-non-nil when the graph has no @Module bindings, so
	// callers can short-circuit with len().
	providesForIdx map[string]map[string]struct{}
	// reachableDirsByFile maps caller-file ID → set of directories
	// reachable from that file (own dir ∪ directories of files reached
	// via EdgeImports). Populated once at the start of ResolveAll/
	// ResolveFile; consulted by resolveMethodCall to drop candidates
	// that live in packages the caller doesn't import. Without this,
	// the name-only fallback picks an arbitrary alphabetically-first
	// candidate across the whole graph, which produced bugs like
	// `RegisterAll` resolving to `OverlayManager.Register` simply
	// because "OverlayManager" sorts before "Registry".
	reachableDirsByFile map[string]map[string]struct{}
	// depModuleIndex bridges Go imports to dep::<module> contract
	// nodes emitted from go.mod. Keyed by RepoPrefix (the dep node's
	// owning repo) so we never link an import in repo A to a dep
	// declared by repo B's go.mod. Each entry list is sorted by
	// modulePath length descending so longest-prefix wins when
	// modules nest (e.g. aws-sdk-go-v2 vs aws-sdk-go-v2/service/s3).
	// Without this index, every dep::* contract node sits in the
	// graph with zero incoming edges — go.mod records the dependency
	// but no edge points consumers at it. Built once per Resolve*
	// pass, torn down at the end.
	depModuleIndex map[string][]depModuleEntry
	// mu serialises resolution phases against the shared graph.
	// Pointer so every Resolver built from the same graph_store.Store
	// locks the same mutex — necessary for MultiIndexer's per-repo
	// goroutines, each of which spawns its own Resolver instance.
	// Without the shared lock, concurrent ResolveAll passes race on
	// edge mutations (resolveImport writes e.To while another
	// goroutine iterates via graph.AllEdges()).
	mu *sync.Mutex

	// lookupCache holds per-pass batched results from GetNodesByIDs /
	// FindNodesByNames. Populated by ResolveAll/ResolveFile before
	// the worker fan-out and cleared on return. Workers consult these
	// maps first; misses fall through to the underlying Store.
	//
	// Without the cache, the resolver fires ~3-10 store point lookups
	// per pending edge — across 10-30k unresolved edges that's 100k+
	// queries, each one a round trip on disk backends (~ms each).
	// With the cache the same information lands in two batched
	// queries per pass.
	nodeByID        map[string]*basetypes.Node
	nodesByName     map[string][]*basetypes.Node
	nodesByQualName map[string]*basetypes.Node

	// lspHelper, when non-nil, is consulted before falling back to
	// AST heuristics for cross-file dispatch in languages whose
	// helper-reported extensions match (today: TS/JS/JSX/TSX via
	// tsserver). See lsp_helper.go for the contract. Set via
	// SetLSPHelper before ResolveAll runs.
	lspHelper semtypes.LSPHelper

	// lspIndex caches a (filePath, oneBasedLine) → *basetypes.Node
	// lookup table populated lazily on first LSP hit per pass so
	// matchNodeByLocation runs in O(1) instead of scanning every
	// node in the file. Cleared between passes.
	lspIndex   map[lspLocKey]*basetypes.Node
	lspIndexMu sync.RWMutex

	// npmAlias, when non-nil, rewrites a JS/TS import specifier that
	// matches an npm-alias dependency key in the importing file's
	// nearest-ancestor package.json. See npm_alias.go for the
	// contract. Set via SetNpmAliasResolver before ResolveAll runs.
	npmAlias NpmAliasResolver

	// workspaceMembers, when non-nil, maps a file path to the
	// package-manager workspace it belongs to. Used to break a
	// same-named import collision in favour of the candidate that
	// shares the importing file's workspace. See
	// workspace_membership.go for the contract. Set via
	// SetWorkspaceMembership before ResolveAll runs.
	workspaceMembers WorkspaceMembership

	// registry 管理注册的 EdgeResolver 和 PostProcessor 插件。
	registry *core.Registry
}

// lspLocKey identifies a node by (filePath, 1-based line) and is the
// key for lspIndex. Tsserver's textDocument/definition reports the
// declaration's start position, which basetypes.Node.StartLine matches.
type lspLocKey struct {
	filePath string
	line     int
}

// depModuleEntry pairs a Go module path (parsed from a dep:: contract
// node ID) with the node itself, so import-path prefix matches can
// jump straight to the target.
type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

// reindexJob captures the resolved state for an edge whose target
// changed during a parallel resolution pass.
//
// Workers operate on shallow clones of each edge (cloneEdgeForResolve
// below) so mutating helpers can write to the clone freely without
// racing with: (a) other workers reading neighbouring edges' fields
// during bucket maintenance, or (b) the serial post-pass that reads
// each edge's To via keyOf. Once the worker phase completes, the
// resolved fields (To, Kind, CrossRepo, Confidence, Origin, Meta) are
// copied onto the real edge and graph.ReindexEdge is called — both
// serially.
//
// Kind is propagated because resolveEdge may promote it after
// resolution (e.g. `*.foo` with EdgeReads that lands on a method gets
// promoted to EdgeReferences so get_callers / find_usages surface the
// method-value reference).
type reindexJob struct {
	edge       *basetypes.Edge
	oldTo      string
	newTo      string
	kind       basetypes.EdgeKind
	crossRepo  bool
	confidence float64
	origin     string
	meta       map[string]any
}

// SetLogger 挂载日志器，使 ResolveAll 输出趟进度（待处理数、周期性计算进度、
// 计算/应用耗时）。传入 nil 会被替换为 no-op，因此未显式配置日志器时 resolver
// 也不会 panic（New 的每个直接调用方都拿到 Nop）。
func (r *Resolver) SetLogger(l *zap.Logger) {
	if l == nil {
		l = zap.NewNop()
	}
	r.logger = l
}

// SetGraph 将 Resolver 重新指向另一个 Store。索引器的内存影子交换路径需要它：
// Resolver 在 indexer-New 时基于磁盘 Store 构造，但在 IndexCtx 期间索引器会把
// 自身的 graph 指针重新赋值为一个内存影子。若没有 SetGraph，Resolver 会持续读取
// （空的）磁盘 Store 并在 len(pending) == 0 处短路，静默地禁用所有 resolver 趟——
// 这对启用了影子交换的后端尤其致命。
//
// 调用时会持有 resolve 互斥锁，使得并发的 ResolveAll / ResolveFile 无法观察到
// 半交换状态的 graph 引用；同时把 mu 切换到新 Store 的 resolve 互斥锁，使后续趟
// 与任何直接基于新 Store 构建的 Resolver 串行。
func (r *Resolver) SetGraph(g graph_store.Store) {
	if g == nil {
		return
	}
	oldMu := r.mu
	if oldMu != nil {
		oldMu.Lock()
	}
	r.graph = g
	r.mu = g.ResolveMutex()
	if oldMu != nil {
		oldMu.Unlock()
	}
}
