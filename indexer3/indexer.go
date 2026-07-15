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
	"github.com/winezer0/codeindex/entrypoints"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/modules"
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

	// Package name index for project-internal import resolution
	packageIndex *modules.PackageIndex

	// Workspace membership for cross-repo resolution
	workspaceFn func(repoPrefix string) string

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

// IndexCtx 对 absRoot 仓库执行全量索引，按 Phase 0→1→2→3 流水线编排。
func (idx *Indexer3) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
	start := time.Now()
	idx.rootPath = absRoot

	if idx.workspaceID == "" {
		idx.workspaceID = filepath.Base(filepath.Clean(absRoot))
	}

	res := &IndexResult{RepoPrefix: idx.config.RepoPrefix}

	// Phase 0: 预备扫描 — 模块清单、工作区、别名
	idx.Phase0PreScan(absRoot)

	// Phase 1: 文件遍历 + 并行解析 → 节点/边写入图
	wr, err := idx.walkRepo(absRoot)
	if err != nil {
		return nil, err
	}
	files := wr.files

	swapRes := idx.maybeShadowSwap(len(files))
	defer idx.restoreShadow(swapRes)

	relPaths := make([]string, 0, len(files))
	for _, wf := range files {
		rel := wf.path
		if filepath.IsAbs(rel) && absRoot != "" {
			rel, _ = filepath.Rel(absRoot, wf.path)
		}
		relPaths = append(relPaths, rel)
	}
	idx.parseFileBatch(absRoot, relPaths, res)

	// Phase 2: 边解析 — UNRS→resolved, 导入, 数据流, 推断
	idx.Phase2ResolveEdges()

	// Phase 3: 图级推导 — 契约匹配, 包装器内联, 路由前缀
	idx.Phase3GraphPasses()

	if err := idx.drainShadow(swapRes); err != nil {
		idx.logger.Warn("drain shadow failed")
	}

	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// parseFileBatch 在文件列表上运行并发解析管道
func (idx *Indexer3) parseFileBatch(absRoot string, relPaths []string, res *IndexResult) {
	workers := idx.config.MaxWorkers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > len(relPaths) {
		workers = len(relPaths)
	}

	if workers <= 1 {
		for _, relPath := range relPaths {
			idx.parseSingleFile(absRoot, relPath, res)
		}
		return
	}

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

// parseSingleFile 解析单个文件：变换、提取、覆盖域过滤、仓库前缀标记、图写入
func (idx *Indexer3) parseSingleFile(absRoot, relPath string, res *IndexResult) {
	fullPath := filepath.Join(absRoot, relPath)

	src, err := os.ReadFile(fullPath)
	if err != nil {
		res.FailedFiles = append(res.FailedFiles, relPath)
		return
	}

	if idx.transforms != nil {
		src = idx.transforms.run(relPath, src)
	}

	lang, _ := idx.effectiveLanguage(relPath, src)
	if lang == "" {
		res.SkippedFiles++
		return
	}

	var result *basetypes.ExtractionResult
	var parseErrs int

	if idx.parsePool != nil {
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
		result = &basetypes.ExtractionResult{Nodes: cr.Nodes, Edges: cr.Edges}
		if cr.HasParseErr {
			parseErrs++
		}
	} else {
		var err error
		result, err = idx.extractFile(relPath, lang, src)
		if err != nil {
			res.FailedFiles = append(res.FailedFiles, relPath)
			return
		}
	}

	// Per-file post-processing
	idx.applyCoverageDomains(relPath, lang, src, result)

	if idx.config.EnableContracts {
		idx.synthesizeContracts(relPath, src, result)
	}

	idx.detectEntrypoints(relPath, lang, result)

	idx.applyRepoPrefix(result.Nodes, result.Edges)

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

// detectEntrypoints marks framework entry point nodes for dead-code analysis.
func (idx *Indexer3) detectEntrypoints(relPath, lang string, result *basetypes.ExtractionResult) {
	if result == nil {
		return
	}
	entrypoints.Detect(relPath, lang, result.Nodes, result.Edges)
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
