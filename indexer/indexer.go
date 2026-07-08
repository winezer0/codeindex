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

	"github.com/winezer0/codeindex/contracts"
	"github.com/winezer0/codeindex/enhance/tsaliasutil"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/crashpool"
	"github.com/winezer0/codeindex/parser/tsmgr"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/semantic/semmgr"
	"go.uber.org/zap"
)

// Indexer is the main entry point for building and maintaining the code graph.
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
	projectID        string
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
	contractRegistry *contracts.Registry
	contractCache    map[string]*contractCacheEntry
	contractCacheMu  sync.RWMutex

	// Shadow swap
	bulkLoaderActive bool

	// Search index upgrade
	upgradeOnce sync.Once

	rootPath string
}

// New creates a new Indexer with the given graph store, parser registry,
// and configuration.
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
		projectID:   cfg.ProjectID,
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
		idx.contractRegistry = contracts.NewRegistry()
		// 契约管线升级：绑定 go/types 编译器精度类型查询
		if p := idx.semanticMgr.GoAnalysisProvider(); p != nil {
			contracts.SetBindingResolver(p)
		}
	}

	return idx, nil
}

// IndexCtx performs a full index of the repository at absRoot.
// It walks the file tree, parses each file, builds the code graph,
// resolves edges, and constructs search indices.
func (idx *Indexer) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
	start := time.Now()
	idx.rootPath = absRoot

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

// parseFileBatch runs the parsing pipeline on a list of files.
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

// parseSingleFile parses one file: transforms, extracts, applies coverage,
// prefixes, and writes to the graph.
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

	// Extract contracts (HTTP/gRPC).
	if idx.config.EnableContracts {
		cons := idx.extractContracts(relPath, src, result.Nodes, result.Edges, nil)
		idx.commitContracts(cons)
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

// extractFile runs in-process parsing for a single file.
func (idx *Indexer) extractFile(relPath, lang string, src []byte) (*basetypes.ExtractionResult, error) {
	ext, ok := idx.registry.GetByLanguage(lang)
	if !ok {
		return nil, fmt.Errorf("no extractor for language %q", lang)
	}
	return ext.Extract(relPath, src)
}

// runPostParsePasses runs edge resolution, dataflow materialization,
// and semantic enrichment after all files have been parsed.
func (idx *Indexer) runPostParsePasses() {
	// Resolve edges (imports, references).
	if idx.resolver == nil {
		idx.resolver = resolver.New(idx.graph)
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
}

// Close releases resources held by the indexer.
func (idx *Indexer) Close() error {
	idx.parsePoolMu.Lock()
	if idx.parsePool != nil {
		idx.parsePool.Close()
		idx.parsePool = nil
	}
	idx.parsePoolMu.Unlock()

	return nil
}

// Graph returns the underlying graph store for inspection in tests.
func (idx *Indexer) Graph() graph_store.Store { return idx.graph }

// SemanticMgr returns the semantic enrichment manager for inspection in tests.
func (idx *Indexer) SemanticMgr() *semmgr.Manager { return idx.semanticMgr }
