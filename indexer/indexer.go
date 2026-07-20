package indexer

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/codeindex/resolver"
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
	resolver         *resolver.Resolver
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
	tsalias *tsalias.Cache

	// Package name index for project-internal import resolution
	packageIndex      *packageindex.PackageIndex
	projectIndex      *projectindex.Index
	moduleSpecs       []manifest.Spec
	moduleWorkspace   *workspace.WorkspaceManifest
	moduleWorkspacePk []workspace.WorkspaceMember

	// Workspace membership for cross-repo resolution
	workspaceFn func(repoPrefix string) string

	// Semantic enrichment
	semanticMgr *semmgr.Manager

	// Shadow swap
	bulkLoaderActive bool

	// Search index upgrade
	upgradeOnce sync.Once

	rootPath string
}

func (idx *Indexer) logPhase(name string, started time.Time) {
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

	phaseStart := time.Now()
	// Build transform pipeline
	idx.transforms = newTransformPipeline(cfg.TransformRules, logger)
	idx.logPhase("new.transform_pipeline", phaseStart)

	// Build exclude matcher (lazy, via excludeOnce)
	if len(cfg.ExcludePatterns) > 0 {
		idx.excludeOnce.Do(func() {
			idx.excludeMatcher = excludes.NewMatcher(cfg.ExcludePatterns)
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
	idx.tsalias = tsalias.New()
	idx.logPhase("new.ts_alias_resolver", phaseStart)

	return idx, nil
}

// IndexCtx 对 absRoot 仓库执行全量索引，按 Phase 0→1→2→3 流水线编排。
func (idx *Indexer) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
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
	// Phase 2: enrich — 确定性 import/module/alias 图增强
	idx.Phase2EnrichGraph()
	idx.logPhase("index.phase2_enrich", phaseStart)

	phaseStart = time.Now()
	// Phase 3: resolver — UNRS 解析、跨文件推导、契约匹配
	idx.Phase3ResolveGraph()
	idx.logPhase("index.phase3_resolver", phaseStart)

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
func (idx *Indexer) Close() error {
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
func (idx *Indexer) Graph() graph_store.Store { return idx.graph }

// SemanticMgr 返回语义增强管理器，供测试中检查
func (idx *Indexer) SemanticMgr() *semmgr.Manager { return idx.semanticMgr }

// PackageIndex 返回包名索引，供测试中检查。
func (idx *Indexer) PackageIndex() *packageindex.PackageIndex {
	return idx.packageIndex
}
