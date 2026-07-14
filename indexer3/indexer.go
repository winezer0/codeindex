package indexer3

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/codeindex/contracts3/matching"
	"github.com/winezer0/codeindex/contracts3/matching/bind"
	"github.com/winezer0/codeindex/contracts3/matching/prefix"
	"github.com/winezer0/codeindex/contracts3/matching/wrapper"
	"github.com/winezer0/codeindex/entrypoints"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/resolver3"
	"github.com/winezer0/codeindex/resolver3/tsaliasutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/crashpool"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/semantic/semmgr"
	"go.uber.org/zap"
)

// Indexer3 是构建和维护代码图的主入口点
type Indexer3 struct {
	graph      graph_store.Store
	indexCount atomic.Int32

	registry         *tsmgr.Registry
	resolver         *resolver3.Resolver
	config           IndexConfig
	transforms       *transformPipeline
	excludeMatcher   *excludes.Matcher
	dirIgnoreMatcher *excludes.Hierarchical
	excludeOnce      sync.Once
	dirIgnoreOnce    sync.Once
	repoPrefix       string
	workspaceID      string
	logger           *zap.Logger

	// Crash isolation
	parsePool   *crashpool.Pool
	parseQuar   *crashpool.Quarantine
	parsePoolMu sync.Mutex

	// TypeScript path alias resolution
	tsalias *tsaliasutil.Resolver

	// Semantic enrichment
	semanticMgr *semmgr.Manager

	// Contract extraction
	contractRegistry *contracts3.Registry

	// Shadow swap
	bulkLoaderActive bool

	// Search index upgrade
	upgradeOnce sync.Once

	rootPath string
}

// New 使用给定的图存储、解析器注册表和配置创建新的 Indexer
func New(
	g graph_store.Store,
	reg *tsmgr.Registry,
	cfg IndexConfig,
	logger *zap.Logger,
) (*Indexer3, error) {
	if logger == nil {
		logger = zap.NewNop()
	}

	idx := &Indexer3{
		graph:       g,
		registry:    reg,
		config:      cfg,
		repoPrefix:  cfg.RepoPrefix,
		workspaceID: cfg.WorkspaceID,
		logger:      logger,
	}

	// Build transform pipeline
	idx.transforms = newTransformPipeline(cfg.TransformRules, logger)

	// Build exclude matcher (lazy, via excludeOnce)
	if len(cfg.ExcludePatterns) > 0 {
		idx.excludeOnce.Do(func() {
			idx.excludeMatcher = excludes.New(cfg.ExcludePatterns)
		})
	}

	// Crash isolation pool
	if cfg.CrashIsolation {
		idx.parsePoolMu.Lock()
		pool, err := crashpool.NewPool(crashpool.Config{
			Workers: runtime.NumCPU(),
			Logger:  logger,
		})
		if err == nil {
			idx.parsePool = pool
			idx.parseQuar = crashpool.LoadQuarantine("")
		}
		idx.parsePoolMu.Unlock()
	}

	// Semantic manager — 两阶段初始化
	// 阶段 1 (NewIndexer3): 注册内置 Provider（tstypes / goanalysis / scip）
	// 阶段 2 (IndexCtx):  按 workspaceRoot 挂载 LSP Router
	idx.semanticMgr = semmgr.NewManager(semmgr.DefaultConfig(), logger)
	idx.semanticMgr.RegisterBuiltinProviders()

	// TypeScript path alias resolver (always enabled)
	idx.tsalias = tsaliasutil.New()

	// Contract registry
	if cfg.EnableContracts {
		idx.contractRegistry = contracts3.NewRegistry()
	}

	return idx, nil
}

// IndexCtx 对 absRoot 仓库执行全量索引
// 遍历文件树、解析每个文件、构建代码图、
// 解析关联边并构建搜索索引
func (idx *Indexer3) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
	start := time.Now()
	idx.rootPath = absRoot

	// 自动推导工作空间标识：取仓库目录名作为默认工作空间。
	// 用户可通过 cfg.WorkspaceID 显式覆盖，非空时优先使用配置值。
	if idx.workspaceID == "" {
		idx.workspaceID = filepath.Base(filepath.Clean(absRoot))
	}

	res := &IndexResult{RepoPrefix: idx.config.RepoPrefix}

	// Stage 1: Walk repo to discover files.
	wr, err := idx.walkRepo(absRoot)
	if err != nil {
		return nil, err
	}
	files := wr.files
	res.StaleFileCount = 0 // Full index, nothing is stale

	// Stage 2: Phase 0 pre-scan — module manifests, workspaces, aliases.
	idx.Phase0PreScan(absRoot)

	// Stage 3: Shadow swap for cold start (first full index).
	swapRes := idx.maybeShadowSwap(len(files))
	defer idx.restoreShadow(swapRes)

	// Stage 3: Parse files concurrently.
	relPaths := make([]string, 0, len(files))
	for _, wf := range files {
		rel := wf.path
		if filepath.IsAbs(rel) && absRoot != "" {
			rel, _ = filepath.Rel(absRoot, wf.path)
		}
		relPaths = append(relPaths, rel)
	}
	idx.parseFileBatch(absRoot, relPaths, res)

	// Stage 4: Resolve edges (import resolution, type inference).
	idx.runPostParsePasses()

	// Stage 5: Drain shadow to disk (cold start bulk load).
	if err := idx.drainShadow(swapRes); err != nil {
		idx.logger.Warn("drain shadow failed")
	}

	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// parseFileBatch 在文件列表上运行解析管道
func (idx *Indexer3) parseFileBatch(absRoot string, relPaths []string, res *IndexResult) {
	workers := idx.config.MaxWorkers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > len(relPaths) {
		workers = len(relPaths)
	}

	if workers <= 1 {
		// Single-threaded path.
		for _, relPath := range relPaths {
			idx.parseSingleFile(absRoot, relPath, res)
		}
		return
	}

	// Worker pool: chunk files and distribute.
	chunkSize := (len(relPaths) + workers - 1) / workers
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		start := w * chunkSize
		end := start + chunkSize
		if end > len(relPaths) {
			end = len(relPaths)
		}
		if start >= end {
			break
		}

		wg.Add(1)
		go func(chunk []string) {
			defer wg.Done()
			for _, relPath := range chunk {
				idx.parseSingleFile(absRoot, relPath, res)
			}
		}(relPaths[start:end])
	}
	wg.Wait()
}

// parseSingleFile 解析单个文件：转换、提取、应用覆盖域、
// 添加仓库前缀并写入图存储
func (idx *Indexer3) parseSingleFile(absRoot, relPath string, res *IndexResult) {
	fullPath := filepath.Join(absRoot, relPath)

	// Read file bytes.
	src, err := os.ReadFile(fullPath)
	if err != nil {
		res.FailedFiles = append(res.FailedFiles, relPath)
		return
	}

	// Apply transforms.
	if idx.transforms != nil {
		src = idx.transforms.run(relPath, src)
	}

	// Detect language.
	lang, _ := idx.effectiveLanguage(relPath, src)
	if lang == "" {
		res.SkippedFiles++
		return
	}

	// Parse the file (with crash isolation if enabled).
	var result *basetypes.ExtractionResult
	var parseErrs int

	if idx.parsePool != nil {
		// Crash-isolated subprocess parsing.
		idx.parsePoolMu.Lock()
		cr := idx.parsePool.Submit(relPath, lang, src)
		idx.parsePoolMu.Unlock()

		if cr.Crashed {
			if idx.parseQuar != nil {
				idx.parseQuar.Add(relPath, cr.Err, 0)
			}
			res.QuarantinedFiles++
			return
		}
		if cr.Panicked || cr.Err != "" {
			res.FailedFiles = append(res.FailedFiles, relPath)
			return
		}
		result = &basetypes.ExtractionResult{
			Nodes: cr.Nodes,
			Edges: cr.Edges,
		}
		if cr.HasParseErr {
			parseErrs++
		}
	} else {
		// In-process parsing.
		var err error
		result, err = idx.extractFile(relPath, lang, src)
		if err != nil {
			res.FailedFiles = append(res.FailedFiles, relPath)
			return
		}
		// In-process parsing doesn't expose parse error count here.
	}

	// ── PER-FILE POST-PROCESSING（单文件后处理）──

	// 覆盖域：按配置过滤 Coverage 节点/边（func_shape / type_shape 等），已裁剪 todos/licenses/ownership。
	idx.applyCoverageDomains(relPath, lang, src, result)

	// 契约合成：parser 事件节点 + regex 兜底 → graph Contract。
	if idx.config.EnableContracts {
		idx.synthesizeContracts(relPath, src, result)
	}

	// 入口点检测：标记框架入口点（死代码分析用）。
	idx.detectEntrypoints(relPath, lang, result)

	// 仓库前缀：为所有节点和边打上仓库命名空间前缀。
	idx.applyRepoPrefix(result.Nodes, result.Edges)

	// 图写入：将当前文件的所有节点和边持久化到图存储。
	idx.graph.AddBatch(result.Nodes, result.Edges)

	res.FileCount++
	res.NodeCount += len(result.Nodes)
	res.EdgeCount += len(result.Edges)
	if parseErrs > 0 {
		res.Errors = append(res.Errors, IndexError{
			FilePath: relPath,
			Error:    fmt.Sprintf("%d parse error(s)", parseErrs),
		})
	}
}

// extractFile 对单个文件执行进程内解析
func (idx *Indexer3) extractFile(relPath, lang string, src []byte) (*basetypes.ExtractionResult, error) {
	ext, ok := idx.registry.GetByLanguage(lang)
	if !ok {
		return nil, fmt.Errorf("no extractor for language %q", lang)
	}
	return ext.Extract(relPath, src)
}

// runPostParsePasses 在所有文件解析完成后执行。
//
// Phase 2: POST-PARSE — 全文件完成后的图操作
// Phase 3: GRAPH — 纯从 graph 读 + 向 graph 写，单次遍历
func (idx *Indexer3) runPostParsePasses() {

	// ── Phase 2: POST-PARSE（仅 graph 操作）──

	// 解析边：UNRS::* 占位符 → 具体 graph 节点 + 导入解析。
	if idx.resolver == nil {
		idx.resolver = resolver3.New(idx.graph)
	}

	// LSP 辅助器：注入编译器级符号解析（TS/JS 等）。
	if idx.config.EnableLSP && idx.semanticMgr != nil {
		if lspHelper := idx.semanticMgr.BuildLSPHelper(idx.rootPath, idx.repoPrefix); lspHelper != nil {
			idx.resolver.SetLSPHelper(lspHelper)
		}
	}

	// 全图解析：UNRS 边 → resolved，导入，框架合成（11 插件），跨仓库解析。
	idx.resolver.ResolveAll()

	// 数据流物化：EdgeArgOf/EdgeReturnsTo 目标 → KindParam 节点。
	idx.materializeDataflowParams()

	// 接口/重写推断：从方法集推断 implements / overrides 边。
	idx.resolver.InferImplements()
	idx.resolver.InferOverrides()

	// 裸名绑定：将 UNRS::<bareName> 边重写到作用域内匹配的局部变量/参数。
	idx.resolver.BindBareNames()

	// 接收者重解析：修复 Go 方法接收者类型边的虚设目标。
	idx.resolver.RebindReceivers()

	// 外部调用合成：为未索引的外部包调用物化占位节点。
	idx.resolver.SynthesizeExternalCalls()

	// TS 别名解析：TypeScript 路径别名（@/* → 实际路径）。
	idx.resolveTypeScriptAliases()

	// 语义增强：LSP 驱动类型解析。
	if idx.semanticMgr != nil {
		roots := map[string]string{idx.config.RepoPrefix: idx.rootPath}
		if results, err := idx.semanticMgr.EnrichAll(idx.graph, roots); err != nil {
			idx.logger.Warn("semantic enrichment failed", zap.Error(err))
		} else if len(results) > 0 {
			idx.logger.Info("semantic enrichment completed",
				zap.Int("providers", len(results)))
		}
	}

	// ── Phase 3: GRAPH（从 graph 读 + 向 graph 写）──

	// 契约后处理：per-file 已合成，此处做匹配 + 富化 + 绑定。
	if idx.contractRegistry != nil {
		// 配对：按契约 ID 配对 provider↔consumer，检测孤儿。
		matchResult := matching.Match(idx.contractRegistry)

		// 将匹配结果写入图：provider↔consumer 契约关系边。
		for _, link := range matchResult.Matched {
			if link.Provider.SymbolID != "" && link.Consumer.SymbolID != "" && link.Provider.SymbolID != link.Consumer.SymbolID {
				idx.graph.AddEdge(&basetypes.Edge{
					From:       link.Provider.SymbolID,
					To:         link.Consumer.SymbolID,
					Kind:       basetypes.EdgeProvides,
					SourceFile: link.Provider.FilePath,
					Line:       link.Provider.Line,
					Confidence: 0.85,
					Origin:     basetypes.OriginASTInferred,
					Meta: map[string]any{
						"contract_id": link.ContractID,
						"cross_repo":  link.CrossRepo,
					},
				})
			}
		}

		// 绑定：基于名称的孤儿 consumer 契约解析。
		for _, orphan := range matchResult.OrphanConsumers {
			if orphan.SymbolID != "" {
				continue
			}
			var candidates []bind.NodeInfo
			for _, n := range idx.graph.GetRepoNodes("") {
				if n == nil || n.Kind == basetypes.KindFile || n.Kind == basetypes.KindContract {
					continue
				}
				candidates = append(candidates, bind.NodeInfo{
					ID: n.ID, Name: n.Name, Kind: string(n.Kind),
					FilePath: n.FilePath, Line: n.StartLine, Meta: n.Meta,
				})
			}
			if resolved, _, ok := bind.ResolveContract(orphan, candidates,
				[]bind.Resolver{bind.NameBasedResolver{}}); ok {
				orphan.SymbolID = resolved
			}
		}

		// 内联包装器：BFS 遍历调用图，展开 /{param} consumer 契约。
		allEdges := idx.graph.GetRepoEdges("")
		revIndex := make(map[string][]*basetypes.Edge)
		for _, e := range allEdges {
			revIndex[e.To] = append(revIndex[e.To], e)
		}

		inlined := wrapper.InlineWrappers(
			idx.contractRegistry.All(),
			func(id string) []*basetypes.Edge { return revIndex[id] },
			func(id string) *basetypes.Node { return idx.graph.GetNode(id) },
			func(n *basetypes.Node) ([]byte, bool) {
				return idx.readSourceForNode(n)
			},
		)
		for _, c := range inlined {
			idx.contractRegistry.Add(c)
		}

		// 路由前缀：检测框架 Router 前缀声明，拼接到契约路径。
		scanFiles := idx.scanFilePaths()
		prefix.JoinRouterPrefixes(idx.contractRegistry, scanFiles, idx.readSourceForPath)
	}
}

// readSourceForNode 从磁盘读取 graph node 对应的源文件内容
func (idx *Indexer3) readSourceForNode(n *basetypes.Node) ([]byte, bool) {
	if n == nil || n.FilePath == "" {
		return nil, false
	}
	diskPath := idx.resolveDiskPath(n.FilePath)
	data, err := os.ReadFile(diskPath)
	if err != nil {
		return nil, false
	}
	return data, true
}

// readSourceForPath 从磁盘读取指定路径的源文件内容
func (idx *Indexer3) readSourceForPath(filePath string) []byte {
	diskPath := idx.resolveDiskPath(filePath)
	data, _ := os.ReadFile(diskPath)
	return data
}

// detectEntrypoints marks framework entry point nodes for dead-code analysis.
func (idx *Indexer3) detectEntrypoints(relPath, lang string, result *basetypes.ExtractionResult) {
	if result == nil {
		return
	}
	entrypoints.Detect(relPath, lang, result.Nodes, result.Edges)
}

// scanFilePaths 返回所有已索引文件的路径列表
func (idx *Indexer3) scanFilePaths() []string {
	nodes := idx.graph.GetRepoNodes(idx.repoPrefix)
	seen := make(map[string]struct{})
	var paths []string
	for _, n := range nodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		if _, ok := seen[n.FilePath]; ok {
			continue
		}
		seen[n.FilePath] = struct{}{}
		paths = append(paths, n.FilePath)
	}
	return paths
}

// resolveDiskPath 将逻辑路径转为磁盘路径
func (idx *Indexer3) resolveDiskPath(filePath string) string {
	if idx.rootPath == "" {
		return filePath
	}
	return filepath.Join(idx.rootPath, filePath)
}

// Close 释放索引器持有的资源
func (idx *Indexer3) Close() error {
	idx.parsePoolMu.Lock()
	if idx.parsePool != nil {
		idx.parsePool.Close()
		idx.parsePool = nil
	}
	idx.parsePoolMu.Unlock()

	return nil
}

// Graph 返回底层图存储，供测试中检查
func (idx *Indexer3) Graph() graph_store.Store { return idx.graph }

// SemanticMgr 返回语义增强管理器，供测试中检查
func (idx *Indexer3) SemanticMgr() *semmgr.Manager { return idx.semanticMgr }
