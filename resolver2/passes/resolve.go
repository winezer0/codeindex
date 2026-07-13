// Package passes 提供 resolver2 的后处理 pass 插件。
//
// resolve.go 核心边解析管线：收集所有 UNRS::* 边 → 预热缓存 →
// 多 worker 并发 resolveEdge → 批量 ReindexEdges。
// 迁移自旧 resolver 的 ResolveAll() 管线。
package passes

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// ──────────────────────────── 常量 ────────────────────────────

const unresolvedPrefix = "UNRS::"

// ──────────────────────────── 类型定义 ────────────────────────────

// NpmAliasResolver 在 JS/TS import specifier 通过 npm 别名时重写它。
// 由外部通过 ResolveContext 注入，nil 表示跳过。
type NpmAliasResolver func(callerFile, specifier string) string

// WorkspaceMembership 将图文件路径映射到包管理器工作区。
// 由外部通过 ResolveContext 注入，nil 表示跳过。
type WorkspaceMembership func(filePath string) string

// ResolveContext 携带单次 pass 的缓存状态和可选回调。
type ResolveContext struct {
	// 预加载缓存（由 warmLookupCache 填充）
	nodeByID        map[string]*basetypes.Node
	nodesByName     map[string][]*basetypes.Node
	nodesByQualName map[string]*basetypes.Node

	// 按趟索引
	dirIndex            map[string][]*basetypes.Node
	lastDirIndex        map[string][]*basetypes.Node
	depModuleIndex      map[string][]depModuleEntry
	reachableDirsByFile map[string]map[string]struct{}
	providesForIdx      map[string]map[string]struct{}

	// 可选外部回调（nil 安全）
	NpmAlias          NpmAliasResolver
	WorkspaceMembers WorkspaceMembership
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

// reindexJob 捕获并行解析阶段中边目标的变更。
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

// ──────────────────────────── 入口 ────────────────────────────

// ResolveAllEdgesPass 是核心边解析 pass，注册名为 "resolve-all-edges"。
var ResolveAllEdgesPass core.Resolver = core.NewNamedResolver(
	"resolve-all-edges",
	core.ResolverFunc(resolveAllEdges),
)

// resolveAllEdges 执行核心边解析管线，返回解析/绑定边的总数。
func resolveAllEdges(g graph_store.Store) int {
	// 1. 收集所有未解析边
	var pending []*basetypes.Edge
	for e := range g.EdgesWithUnresolvedTarget() {
		pending = append(pending, e)
	}
	if len(pending) == 0 {
		return 0
	}

	// 2. 构建 pass 索引
	ctx := &ResolveContext{}
	buildDirIndexes(g, ctx)
	buildDepModuleIndex(g, ctx)
	buildReachabilityIndex(g, ctx)
	buildProvidesForIndex(g, ctx)

	// 3. 预热查找缓存
	warmLookupCache(g, ctx, pending)

	// 4. Worker pool 并发 resolveEdge
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if workers > len(pending) {
		workers = len(pending)
	}

	type workerResult struct {
		stats core.ResolveStats
		jobs  []reindexJob
	}
	results := make([]workerResult, workers)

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
			wr := &results[idx]
			jobs := make([]reindexJob, 0, len(slice))
			for _, e := range slice {
				clone := cloneEdgeForResolve(e)
				oldTo, changed := resolveEdge(g, ctx, clone, &wr.stats)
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
				releaseResolverClone(clone)
			}
			wr.jobs = jobs
		}(w, pending[start:end])
	}
	wg.Wait()

	// 5. 序列化应用变更 + 批量 ReindexEdges
	totalJobs := 0
	for i := range results {
		totalJobs += len(results[i].jobs)
	}
	reindexBatch := make([]graph_store.EdgeReindex, 0, totalJobs)
	for i := range results {
		for _, j := range results[i].jobs {
			j.edge.To = j.newTo
			j.edge.Kind = j.kind
			j.edge.CrossRepo = j.crossRepo
			j.edge.Confidence = j.confidence
			j.edge.Origin = j.origin
			j.edge.Meta = j.meta
			reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: j.edge, OldTo: j.oldTo})
		}
	}
	g.ReindexEdges(reindexBatch)

	// 6. 跨包名称匹配守卫
	if closure := buildImportClosure(g); len(closure) > 0 {
		for i := range results {
			guardCrossPackageCallEdges(g, closure, results[i].jobs)
		}
	}

	// 7. 汇总统计
	var total core.ResolveStats
	for i := range results {
		total.Resolved += results[i].stats.Resolved
		total.Unresolved += results[i].stats.Unresolved
		total.External += results[i].stats.External
	}
	return total.Resolved + total.External
}

// ──────────────────────────── 索引构建 ────────────────────────────

// buildDirIndexes 构建 dirIndex（精确目录匹配）和 lastDirIndex（最后组件匹配）。
func buildDirIndexes(g graph_store.Store, ctx *ResolveContext) {
	ctx.dirIndex = make(map[string][]*basetypes.Node, 128)
	ctx.lastDirIndex = make(map[string][]*basetypes.Node, 128)
	for n := range g.NodesByKind(basetypes.KindFile) {
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		ctx.dirIndex[dir] = append(ctx.dirIndex[dir], n)
		last := lastPathComponent(dir)
		if last != "" && last != dir {
			ctx.lastDirIndex[last] = append(ctx.lastDirIndex[last], n)
		}
	}
}

// buildDepModuleIndex 收集 dep::<module-path> 合约节点，按仓库分组。
func buildDepModuleIndex(g graph_store.Store, ctx *ResolveContext) {
	by := make(map[string][]depModuleEntry)
	for n := range g.NodesByKind(basetypes.KindContract) {
		mp := extractModulePath(n.ID)
		if mp == "" || strings.Contains(mp, "::") {
			continue
		}
		by[n.PkgName] = append(by[n.PkgName], depModuleEntry{
			modulePath: mp,
			node:       n,
		})
	}
	ctx.depModuleIndex = by
}

// extractModulePath 从节点 ID 中提取模块路径。
func extractModulePath(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.PkgName != "" && tn.Source == basetypes.SourceExt {
		return tn.PkgName
	}
	return ""
}

// buildReachabilityIndex 遍历 EdgeImports 边，构建调用方 → 可到达目录的映射。
func buildReachabilityIndex(g graph_store.Store, ctx *ResolveContext) {
	idx := make(map[string]map[string]struct{})

	addDir := func(callerFileID, dir string) {
		if callerFileID == "" || dir == "" {
			return
		}
		set, ok := idx[callerFileID]
		if !ok {
			set = make(map[string]struct{})
			idx[callerFileID] = set
		}
		set[dir] = struct{}{}
	}

	// 种子：每个索引文件自身的目录
	for n := range g.NodesByKind(basetypes.KindFile) {
		addDir(n.ID, filepath.Dir(n.FilePath))
	}

	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		var importedDir string
		switch {
		case repoutils.IsUnresolvedTarget(e.To) &&
			strings.HasPrefix(repoutils.UnresolvedName(e.To), "import::"):
			path := strings.TrimPrefix(repoutils.UnresolvedName(e.To), "import::")
			if files := ctx.dirIndex[path]; len(files) > 0 {
				importedDir = filepath.Dir(files[0].FilePath)
			} else if last := lastPathComponent(path); last != "" {
				if files := ctx.lastDirIndex[last]; len(files) > 0 {
					importedDir = filepath.Dir(files[0].FilePath)
				}
			}
		case basetypes.IsExternalSource(e.To):
		default:
			if n := g.GetNode(e.To); n != nil && n.Kind == basetypes.KindFile {
				importedDir = filepath.Dir(n.FilePath)
			}
		}
		if importedDir != "" {
			addDir(e.From, importedDir)
		}
	}

	ctx.reachableDirsByFile = idx
}

// buildProvidesForIndex 物化 @Module provides → useClass 绑定。
func buildProvidesForIndex(g graph_store.Store, ctx *ResolveContext) {
	idx := make(map[string]map[string]struct{})
	for ed := range g.EdgesByKind(basetypes.EdgeProvides) {
		if ed.Meta == nil {
			continue
		}
		pf, _ := ed.Meta["provides_for"].(string)
		if pf == "" {
			continue
		}
		if b, _ := ed.Meta["binding"].(string); b != "useClass" {
			continue
		}
		to := ed.To
		var name string
		if repoutils.IsUnresolvedTarget(to) {
			name = repoutils.UnresolvedName(to)
		} else if tn := basetypes.ParseUnifiedNodeID(to); tn.Name != "" {
			name = tn.Name
		} else if cut := strings.LastIndex(to, "::"); cut >= 0 {
			name = to[cut+2:]
		} else {
			name = to
		}
		set, ok := idx[pf]
		if !ok {
			set = make(map[string]struct{})
			idx[pf] = set
		}
		set[name] = struct{}{}
	}
	ctx.providesForIdx = idx
}

// filterByReachability 过滤候选节点到调用方通过导入可到达的范围内。
func filterByReachability(ctx *ResolveContext, callerFileID string, candidates []*basetypes.Node) []*basetypes.Node {
	if ctx.reachableDirsByFile == nil || callerFileID == "" {
		return candidates
	}
	reachable, ok := ctx.reachableDirsByFile[callerFileID]
	if !ok || len(reachable) == 0 {
		return candidates
	}
	out := make([]*basetypes.Node, 0, len(candidates))
	for _, c := range candidates {
		if _, ok := reachable[filepath.Dir(c.FilePath)]; ok {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return candidates
	}
	return out
}

// ──────────────────────────── 工具函数 ────────────────────────────

func lastPathComponent(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func dirMatchesImport(dir, importPath string) bool {
	return core.PathMatcher{}.DirMatchesImport(dir, importPath)
}

// identifierFromTarget 从解析器目标字符串中提取裸标识符。
func identifierFromTarget(target string) string {
	switch {
	case strings.HasPrefix(target, "*."):
		return strings.TrimPrefix(target, "*.")
	case strings.HasPrefix(target, "extern::"):
		spec := strings.TrimPrefix(target, "extern::")
		if sep := strings.LastIndex(spec, "::"); sep >= 0 {
			return spec[sep+2:]
		}
		return ""
	case strings.HasPrefix(target, "import::"),
		strings.HasPrefix(target, "pyrel::"),
		strings.HasPrefix(target, "grpc::"):
		return ""
	}
	return target
}

// ──────────────────────────── npm 别名 ────────────────────────────

func rewriteNpmAliasImport(fn NpmAliasResolver, callerFile, importPath string) (string, bool) {
	if fn == nil || callerFile == "" || importPath == "" {
		return importPath, false
	}
	if real := fn(callerFile, importPath); real != "" && real != importPath {
		return real, true
	}
	return importPath, false
}

func npmPackagePrefix(specifier string) string {
	if strings.HasPrefix(specifier, "@") {
		first := strings.IndexByte(specifier, '/')
		if first < 0 {
			return ""
		}
		second := strings.IndexByte(specifier[first+1:], '/')
		if second < 0 {
			return ""
		}
		return specifier[:first+1+second]
	}
	if i := strings.IndexByte(specifier, '/'); i >= 0 {
		return specifier[:i]
	}
	return ""
}

// ──────────────────────────── 工作区偏好 ────────────────────────────

func preferSameWorkspaceFile(fn WorkspaceMembership, callerFile string, candidates []*basetypes.Node) *basetypes.Node {
	if fn == nil || callerFile == "" || len(candidates) < 2 {
		return nil
	}
	callerWS := fn(callerFile)
	if callerWS == "" {
		return nil
	}
	var match *basetypes.Node
	for _, n := range candidates {
		if n == nil || n.Kind != basetypes.KindFile {
			continue
		}
		if fn(n.FilePath) != callerWS {
			continue
		}
		if match != nil {
			return nil
		}
		match = n
	}
	return match
}
