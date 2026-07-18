package indexer3

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/modules"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/resolver3"
	"github.com/winezer0/codeindex/resolver3/tsaliasutil"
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

func (idx *Indexer3) logPhase(name string, started time.Time) {
	if idx.logger == nil {
		return
	}
	idx.logger.Debug("indexer phase completed", zap.String("phase", name), zap.Int64("elapsed_ms", time.Since(started).Milliseconds()))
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

	phaseStart := time.Now()
	// Build transform pipeline
	idx.transforms = newTransformPipeline(cfg.TransformRules, logger)
	idx.logPhase("new.transform_pipeline", phaseStart)

	// Build exclude matcher (lazy, via excludeOnce)
	if len(cfg.ExcludePatterns) > 0 {
		idx.excludeOnce.Do(func() {
			idx.excludeMatcher = excludes.New(cfg.ExcludePatterns)
		})
	}

	phaseStart = time.Now()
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
	idx.logPhase("new.crash_pool", phaseStart)

	phaseStart = time.Now()
	// Semantic manager — 两阶段初始化
	if !cfg.DisableSemanticEnrichment {
		idx.semanticMgr = semmgr.NewManager(semanticConfigFor(cfg), logger)
		idx.semanticMgr.RegisterBuiltinProviders()
	}
	idx.logPhase("new.semantic_manager", phaseStart)

	phaseStart = time.Now()
	// TypeScript path alias resolver (always enabled)
	idx.tsalias = tsaliasutil.New()
	idx.logPhase("new.ts_alias_resolver", phaseStart)

	phaseStart = time.Now()
	// Contract registry
	if cfg.EnableContracts {
		idx.contractRegistry = contracts3.NewRegistry()
	}
	idx.logPhase("new.contract_registry", phaseStart)

	return idx, nil
}

// IndexCtx 对 absRoot 仓库执行全量索引，按 Phase 0→1→2→3 流水线编排。
func (idx *Indexer3) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
	start := time.Now()
	phaseStart := start
	idx.rootPath = absRoot

	if idx.workspaceID == "" {
		idx.workspaceID = filepath.Base(filepath.Clean(absRoot))
	}

	res := &IndexResult{RepoPrefix: idx.config.RepoPrefix}

	// Phase 0: 预备扫描 — 模块清单、工作区、别名
	idx.Phase0PreScan(absRoot)
	idx.logPhase("index.phase0_pre_scan", phaseStart)

	phaseStart = time.Now()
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
	idx.logPhase("index.phase1_parse", phaseStart)

	phaseStart = time.Now()
	// Phase 2: 边解析 — UNRS→resolved, 导入, 数据流, 推断
	idx.Phase2ResolveEdges()
	idx.logPhase("index.phase2_resolve", phaseStart)

	phaseStart = time.Now()
	// Phase 3: 图级推导 — 契约匹配, 包装器内联, 路由前缀
	idx.Phase3GraphPasses()
	idx.logPhase("index.phase3_graph_passes", phaseStart)

	phaseStart = time.Now()
	if err := idx.drainShadow(swapRes); err != nil {
		idx.logger.Warn("drain shadow failed")
	}
	idx.logPhase("index.drain_shadow", phaseStart)
	idx.logPhase("index.total", start)

	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// Close 释放索引器持有的资源，包括解析池和语义增强管理器
func (idx *Indexer3) Close() error {
	var errs []error

	idx.parsePoolMu.Lock()
	if idx.parsePool != nil {
		idx.parsePool.Close()
		idx.parsePool = nil
	}
	idx.parsePoolMu.Unlock()

	if idx.semanticMgr != nil {
		if err := idx.semanticMgr.Close(); err != nil {
			errs = append(errs, fmt.Errorf("semantic manager: %w", err))
		}
		idx.semanticMgr = nil
	}

	if len(errs) > 0 {
		return fmt.Errorf("indexer close errors: %v", errs)
	}
	return nil
}

// Graph 返回底层图存储，供测试中检查
func (idx *Indexer3) Graph() graph_store.Store { return idx.graph }

// SemanticMgr 返回语义增强管理器，供测试中检查
func (idx *Indexer3) SemanticMgr() *semmgr.Manager { return idx.semanticMgr }

// PackageIndex 返回包名索引，供测试中检查。
func (idx *Indexer3) PackageIndex() *modules.PackageIndex {
	return idx.packageIndex
}
