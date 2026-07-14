package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/binding"
	"github.com/winezer0/codeindex/contracts2/routeprefix"
	"github.com/winezer0/codeindex/contracts2/wrapper"
	"github.com/winezer0/codeindex/enhance/tsaliasutil"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/resolver2"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/crashpool"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/semantic/semmgr"
	"go.uber.org/zap"
)

// Indexer 是构建和维护代码图的主入口点
type Indexer struct {
	graph      graph_store.Store
	indexCount atomic.Int32

	registry         *tsmgr.Registry
	resolver         *resolver2.Resolver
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
	contractRegistry *contracts2.Registry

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
) (*Indexer, error) {
	if logger == nil {
		logger = zap.NewNop()
	}

	idx := &Indexer{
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
	// 阶段 1 (NewIndexer): 注册内置 Provider（tstypes / goanalysis / scip）
	// 阶段 2 (IndexCtx):  按 workspaceRoot 挂载 LSP Router
	idx.semanticMgr = semmgr.NewManager(semmgr.DefaultConfig(), logger)
	idx.semanticMgr.RegisterBuiltinProviders()

	// TypeScript path alias resolver (always enabled)
	idx.tsalias = tsaliasutil.New()

	// Contract registry
	if cfg.EnableContracts {
		idx.contractRegistry = contracts2.NewRegistry()
	}

	return idx, nil
}

// IndexCtx 对 absRoot 仓库执行全量索引
// 遍历文件树、解析每个文件、构建代码图、
// 解析关联边并构建搜索索引
func (idx *Indexer) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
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

	// Stage 2: Shadow swap for cold start (first full index).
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
func (idx *Indexer) parseFileBatch(absRoot string, relPaths []string, res *IndexResult) {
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
func (idx *Indexer) parseSingleFile(absRoot, relPath string, res *IndexResult) {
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

	// Apply coverage domains (todos, licenses, ownership, etc.).
	idx.applyCoverageDomains(relPath, lang, src, result)

	// Synthesize contracts from parser events + regex extractors → graph.
	if idx.config.EnableContracts {
		idx.synthesizeContracts(relPath, src, result)
	}

	// Apply repo prefix to all nodes and edges.
	idx.applyRepoPrefix(result.Nodes, result.Edges)

	// Write to graph.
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
func (idx *Indexer) extractFile(relPath, lang string, src []byte) (*basetypes.ExtractionResult, error) {
	ext, ok := idx.registry.GetByLanguage(lang)
	if !ok {
		return nil, fmt.Errorf("no extractor for language %q", lang)
	}
	return ext.Extract(relPath, src)
}

// runPostParsePasses 在所有文件解析完成后，执行边缘解析、数据流材料化和语义增强。
func (idx *Indexer) runPostParsePasses() {
	// Resolve edges (imports, references).
	if idx.resolver == nil {
		idx.resolver = resolver2.New(idx.graph)
	}

	// Inject LSP helper for enhanced symbol resolution (TypeScript/JavaScript/etc.)
	if idx.config.EnableLSP && idx.semanticMgr != nil {
		if lspHelper := idx.semanticMgr.BuildLSPHelper(idx.rootPath, idx.repoPrefix); lspHelper != nil {
			idx.resolver.SetLSPHelper(lspHelper)
		}
	}

	idx.resolver.ResolveAll()

	// Materialize dataflow parameters (EdgeArgOf/EdgeReturnsTo → KindParam).
	idx.materializeDataflowParams()

	// Infer interface implementations and method overrides.
	idx.resolver.InferImplements()
	idx.resolver.InferOverrides()

	// Resolve TypeScript path aliases (imports with paths like @/*, @components/*)
	idx.resolveTypeScriptAliases()

	// Semantic enrichment.
	if idx.semanticMgr != nil {
		roots := map[string]string{idx.config.RepoPrefix: idx.rootPath}
		if results, err := idx.semanticMgr.EnrichAll(idx.graph, roots); err != nil {
			idx.logger.Warn("semantic enrichment failed", zap.Error(err))
		} else if len(results) > 0 {
			idx.logger.Info("semantic enrichment completed",
				zap.Int("providers", len(results)))
		}
	}

	// Contract post-processing: matcher + wrapper + route prefix.
	if idx.contractRegistry != nil {
		// 1. Match providers and consumers
		matchResult := contracts2.Match(idx.contractRegistry)
		_ = matchResult

		// 2. Bind unresolved orphan contracts to graph nodes
		for _, orphan := range matchResult.OrphanConsumers {
			if orphan.SymbolID != "" {
				continue
			}
			var candidates []binding.NodeInfo
			for _, n := range idx.graph.GetRepoNodes("") {
				if n == nil || n.Kind == basetypes.KindFile || n.Kind == basetypes.KindContract {
					continue
				}
				candidates = append(candidates, binding.NodeInfo{
					ID: n.ID, Name: n.Name, Kind: string(n.Kind),
					FilePath: n.FilePath, Line: n.StartLine, Meta: n.Meta,
				})
			}
			if resolved, _, ok := binding.ResolveContract(orphan, candidates,
				[]binding.Resolver{binding.NameBasedResolver{}}); ok {
				orphan.SymbolID = resolved
			}
		}

		// 3. Build reverse edge index for InlineWrappers
		allEdges := idx.graph.GetRepoEdges("")
		revIndex := make(map[string][]*basetypes.Edge)
		for _, e := range allEdges {
			revIndex[e.To] = append(revIndex[e.To], e)
		}

		// 4. Inline wrapper functions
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

		// 2. Join router prefixes
		scanFiles := idx.scanFilePaths()
		routeprefix.JoinRouterPrefixes(idx.contractRegistry, scanFiles, idx.readSourceForPath)
	}
}

// readSourceForNode 从磁盘读取 graph node 对应的源文件内容
func (idx *Indexer) readSourceForNode(n *basetypes.Node) ([]byte, bool) {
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
func (idx *Indexer) readSourceForPath(filePath string) []byte {
	diskPath := idx.resolveDiskPath(filePath)
	data, _ := os.ReadFile(diskPath)
	return data
}

// scanFilePaths 返回所有已索引文件的路径列表
func (idx *Indexer) scanFilePaths() []string {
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
func (idx *Indexer) resolveDiskPath(filePath string) string {
	if idx.rootPath == "" {
		return filePath
	}
	return filepath.Join(idx.rootPath, filePath)
}

// Close 释放索引器持有的资源
func (idx *Indexer) Close() error {
	idx.parsePoolMu.Lock()
	if idx.parsePool != nil {
		idx.parsePool.Close()
		idx.parsePool = nil
	}
	idx.parsePoolMu.Unlock()

	return nil
}

// Graph 返回底层图存储，供测试中检查
func (idx *Indexer) Graph() graph_store.Store { return idx.graph }

// SemanticMgr 返回语义增强管理器，供测试中检查
func (idx *Indexer) SemanticMgr() *semmgr.Manager { return idx.semanticMgr }
