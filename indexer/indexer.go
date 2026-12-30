package indexer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/dataflow"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/indexer/internal/preparse"
	routeengine "github.com/winezer0/codeindex/indexer/internal/routemap"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/precontext/importconfig"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/codeindex/resolver"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/crashpool"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/semantic/semmgr"
)

// Indexer is the main entry point for building and maintaining the code graph
type Indexer struct {
	graph                 graph_store.ContextGraphWriter
	indexCount            atomic.Int32
	resultMu              sync.Mutex
	pendingDataflowStore  resolverpipeline.PendingDataflowStore
	managePendingDataflow bool
	registry              *tsmgr.Registry
	resolver              *resolver.Resolver
	config                IndexConfig
	progress              *indexprogress.Publisher
	transforms            *preparse.Pipeline
	repoPrefix            string
	workspaceID           string
	logger                *slog.Logger
	// Crash isolation
	parsePool   *crashpool.Pool
	parseQuar   *crashpool.Quarantine
	parsePoolMu sync.RWMutex
	// Phase0 parser precontext
	prectx *precontext.Context
	// Workspace membership for cross-repo resolution
	workspaceFn func(repoPrefix string) string
	// Semantic enrichment
	semanticMgr *semmgr.Manager
	// Search index upgrade
	upgradeOnce sync.Once
	closeMu     sync.RWMutex
	closeOnce   sync.Once
	closed      atomic.Bool
	closeErr    error
	rootPath    string
	importNames importconfig.Overrides
	phase1Stats phase1Profile
	// contextContractRebuild marks a stale persisted graph. A stale graph must
	// be replaced through the scoped shadow transaction before it is removed.
	contextContractRebuild bool
}

const errConstantValueCapability = "indexer requires constant value replacement capability"

// NewRegistry creates the standard parser registry owned by codeindex.
func NewRegistry() *tsmgr.Registry {
	return NewRegistryWithOptions(pipeline.DefaultExtractOptions())
}

// NewRegistryWithOptions creates the standard parser registry with stage options applied.
func NewRegistryWithOptions(options pipeline.ExtractOptions) *tsmgr.Registry {
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	return registry
}
func (idx *Indexer) logPhase(name string, started time.Time) {
	if idx.logger == nil {
		return
	}
	idx.logger.Debug("indexer phase completed", slog.String("phase", name), slog.Int64("elapsed_ms", time.Since(started).Milliseconds()))
}

// New creates a new Indexer with the given graph store, parser registry, and configuration
func New(
	g graph_store.ContextGraphWriter,
	reg *tsmgr.Registry,
	cfg IndexConfig,
	logger *slog.Logger,
) (*Indexer, error) {
	if _, ok := g.(graph_store.ContextConstantValueWriter); !ok {
		return nil, fmt.Errorf(errConstantValueCapability)
	}
	if !basetypes.ValidRuntimeEnvironment(cfg.RuntimeEnvironment) {
		return nil, fmt.Errorf("invalid runtime environment %q", cfg.RuntimeEnvironment)
	}
	for language, environment := range cfg.SystemEnvironments {
		if strings.TrimSpace(language) == "" || language != strings.TrimSpace(language) {
			return nil, fmt.Errorf("system environment requires a canonical language name")
		}
		if err := environment.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", language, err)
		}
	}
	cfg.SystemEnvironments = maps.Clone(cfg.SystemEnvironments)
	cfg.ParserOptions = effectiveParserOptions(cfg)
	if logger == nil {
		logger = logging.Nop()
	}
	idx := &Indexer{
		graph:                 g,
		registry:              reg,
		config:                cfg,
		progress:              progressPublisher(cfg),
		repoPrefix:            cfg.RepoPrefix,
		workspaceID:           cfg.WorkspaceID,
		logger:                logger,
		pendingDataflowStore:  dataflow.NewStore(),
		managePendingDataflow: true,
	}
	phaseStart := time.Now()
	// Build transform pipeline
	idx.transforms = preparse.NewPipeline(logger, reg)
	idx.logPhase("new.transform_pipeline", phaseStart)
	phaseStart = time.Now()
	// Crash isolation pool
	if cfg.CrashIsolation {
		idx.parsePoolMu.Lock()
		pool, err := crashpool.NewPool(crashpool.Config{
			Workers:        workerCount(cfg.MaxWorkers),
			Logger:         logger,
			ExtractOptions: cfg.ParserOptions,
		})
		if err == nil {
			idx.parsePool = pool
			idx.parseQuar = crashpool.LoadQuarantine("")
		}
		idx.parsePoolMu.Unlock()
	}
	idx.logPhase("new.crash_pool", phaseStart)
	phaseStart = time.Now()
	// Semantic manager — two-phase initialization
	if cfg.EnableSemanticPhase {
		idx.semanticMgr = semmgr.NewManager(semanticConfigFor(cfg), logger)
		idx.semanticMgr.RegisterBuiltinProviders()
	}
	idx.logPhase("new.semantic_manager", phaseStart)
	return idx, nil
}

func effectiveParserOptions(config IndexConfig) pipeline.ExtractOptions {
	options := cloneParserOptions(config.ParserOptions)
	if config.DisableValueFlow {
		delete(options.EnabledStages, pipeline.StageBaseValueFlow)
		delete(options.EnabledStages, pipeline.StageFullValueFlow)
		options.DisabledStages[pipeline.StageBaseValueFlow] = true
		options.DisabledStages[pipeline.StageFullValueFlow] = true
	}
	return options
}

// IndexCtx performs a full index of the absRoot repository, orchestrated as a Phase 0→1→2→3 pipeline.
func (idx *Indexer) IndexCtx(ctx context.Context, absRoot string) (*IndexResult, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if err := idx.beginIndex(); err != nil {
		return nil, err
	}
	defer idx.endIndex()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	preScan := idx.progress.Start(indexprogress.PhaseDiscovery, indexprogress.OperationScanRepositoryLayout, indexprogress.UnitOperations, 1, 0)
	exclusionSpec := idx.config.ExclusionSpec()
	layout := precontext.ScanLayoutContext(ctx, precontext.ScanInput{
		RootPath:    absRoot,
		RepoPrefix:  idx.repoPrefix,
		WorkspaceID: idx.workspaceID,
		Exclusions:  &exclusionSpec,
	})
	var preScanErr error
	if len(layout.Errors) > 0 {
		preScanErr = errors.Join(layout.Errors...)
	} else if len(layout.Repos) == 0 {
		preScanErr = errors.New("scan precontext: no repositories discovered")
	}
	preScan.Finish(preScanErr, 1)
	for _, err := range layout.Errors {
		idx.logger.WarnContext(ctx, "precontext scan failed", slog.Any("error", err))
	}
	if len(layout.Errors) > 0 {
		return nil, fmt.Errorf("scan precontext: %w", errors.Join(layout.Errors...))
	}
	if len(layout.Repos) == 0 {
		return nil, fmt.Errorf("scan precontext: no repositories discovered")
	}
	if len(layout.Repos) == 1 {
		// IndexCtx already holds the lifecycle read lock. Calling the public
		// IndexPrecontext method here would acquire it a second time and can
		// deadlock if Close is waiting for the outer read lock.
		return idx.indexPrecontext(ctx, layout.Repos[0], true)
	}
	return idx.IndexLayout(ctx, layout)
}

// IndexLayout executes single-project multi-repo indexing using a completed project layout context.
func (idx *Indexer) IndexLayout(ctx context.Context, layout *precontext.Layout) (*IndexResult, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if layout == nil || len(layout.Repos) == 0 {
		return nil, fmt.Errorf("precontext layout is empty")
	}
	if len(layout.Errors) > 0 {
		return nil, fmt.Errorf("precontext layout contains errors: %w", errors.Join(layout.Errors...))
	}
	workspaceID := layout.WorkspaceID
	if workspaceID == "" {
		workspaceID = filepath.Base(layout.RootPath)
	}
	mi := NewMultiIndexer(idx.graph, idx.registry, idx.logger)
	repoPrefixes := make([]string, 0, len(layout.Repos))
	repoConfigs := make([]RepoConfig, 0, len(layout.Repos))
	for _, pc := range layout.Repos {
		if pc.Repo.WorkspaceID == "" {
			pc.Repo.WorkspaceID = workspaceID
		}
		cfg := idx.config
		cfg.RepoPrefix = pc.Repo.RepoPrefix
		cfg.WorkspaceID = pc.Repo.WorkspaceID
		repoPrefixes = append(repoPrefixes, pc.Repo.RepoPrefix)
		repoConfigs = append(repoConfigs, RepoConfig{
			Precontext: pc,
			Config:     cfg,
		})
	}
	mi.RegisterWorkspace(workspaceID, repoPrefixes)
	result, err := mi.IndexAll(ctx, repoConfigs)
	if err != nil {
		return nil, err
	}
	return combineMultiIndexResult(result, idx.repoPrefix), nil
}

// IndexPrecontext executes the parser-to-resolver pipeline using a completed Phase0 precontext.
func (idx *Indexer) IndexPrecontext(ctx context.Context, pc *precontext.Context) (*IndexResult, error) {
	return idx.indexPrecontext(ctx, pc, true)
}

// indexPrecontext builds one repository graph and optionally runs repository-local resolution.
func (idx *Indexer) indexPrecontext(ctx context.Context, pc *precontext.Context, resolve bool) (*IndexResult, error) {
	if err := idx.beginIndex(); err != nil {
		return nil, err
	}
	defer idx.endIndex()
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	start := time.Now()
	phaseStart := start
	if pc == nil {
		return nil, fmt.Errorf("precontext is nil")
	}
	if err := validateParserPrecontext(pc); err != nil {
		return nil, err
	}
	idx.prectx = pc
	if idx.managePendingDataflow {
		if err := idx.resetPendingDataflowFacts(); err != nil {
			return nil, fmt.Errorf("reset pending dataflow: %w", err)
		}
		defer func() { _ = idx.resetPendingDataflowFacts() }()
	}
	absRoot := pc.Repo.RootPath
	idx.rootPath = absRoot
	idx.repoPrefix = pc.Repo.RepoPrefix
	idx.workspaceID = pc.Repo.WorkspaceID
	contextOperation := idx.progress.Start(indexprogress.PhaseContext, indexprogress.OperationPrepareContext, indexprogress.UnitOperations, 1, 0)
	contextRebuilt, err := idx.prepareContextContract(ctx)
	if err != nil {
		contextOperation.Finish(err, 0)
		return nil, err
	}
	importNames, err := importconfig.Load(absRoot)
	if err != nil {
		contextOperation.Finish(err, 0)
		return nil, fmt.Errorf("load .codeindex.imports.yaml: %w", err)
	}
	idx.importNames = importNames
	contextOperation.Finish(nil, 1)
	res := &IndexResult{RepoPrefix: idx.repoPrefix, ContextContractRebuilt: contextRebuilt}
	idx.logPhase("index.phase0_prepare", phaseStart)
	phaseStart = time.Now()
	walkOperation := idx.progress.Start(indexprogress.PhaseWalk, indexprogress.OperationWalkFiles, indexprogress.UnitFiles, 0, 0)
	// Phase 1: file walk + parallel parsing → node/edge graph writes
	wr, err := sourcewalk.Walk(ctx, sourcewalk.Options{
		RootPath: absRoot, MaxFileSize: idx.config.MaxFileSize,
		ExclusionPolicy: idx.prectx.ExclusionPolicy, Detector: idx.transforms,
	})
	if err != nil {
		walkOperation.Finish(err, 0)
		return nil, err
	}
	files := wr.Files
	walkOperation.Finish(nil, len(files))
	idx.logPhase("index.phase1_walk", phaseStart)
	swapRes, err := idx.maybeShadowSwap(ctx, len(files))
	if err != nil {
		return nil, err
	}
	defer idx.restoreShadow(swapRes)
	projectIDs := []string{"."}
	if idx.prectx.ProjectIndex != nil {
		projectIDs = projectIDs[:0]
		for _, project := range idx.prectx.ProjectIndex.Projects() {
			if project.ID == "" {
				projectIDs = append(projectIDs, ".")
			} else {
				projectIDs = append(projectIDs, project.ID)
			}
		}
	}
	scopeOperation := idx.progress.Start(indexprogress.PhaseContext, indexprogress.OperationRegisterScopes, indexprogress.UnitOperations, 1, 0)
	if err := graphboundary.RegisterScopes(ctx, idx.graph, idx.prectx.Repo.WorkspaceID, idx.prectx.Repo.RepoPrefix, projectIDs); err != nil {
		scopeOperation.Finish(err, 0)
		return nil, err
	}
	scopeOperation.Finish(nil, 1)
	relPaths := make([]string, 0, len(files))
	for _, wf := range files {
		rel := wf.Path
		if filepath.IsAbs(rel) && absRoot != "" {
			rel, _ = filepath.Rel(absRoot, wf.Path)
		}
		relPaths = append(relPaths, rel)
	}
	phaseStart = time.Now()
	idx.parseFileBatch(ctx, absRoot, relPaths, res)
	idx.logPhase("index.phase1_parse", phaseStart)
	detachOperation := idx.progress.Start(indexprogress.PhaseEnrich, indexprogress.OperationDetachDataflow, indexprogress.UnitOperations, 1, 0)
	if err := dataflow.DetachPreexistingDataflowEdges(ctx, idx.graph, idx.pendingDataflowStore, func(fact *basetypes.DataflowFact) {
		dataflow.RescopePendingFact(fact, dataflow.ScopeOptions{
			ProjectIDForFile:  idx.projectIDForRelPath,
			ScopeIDForProject: idx.scopeIDForProject,
		})
	}); err != nil {
		detachOperation.Finish(err, 0)
		return nil, fmt.Errorf("prepare preexisting dataflow: %w", err)
	}
	detachOperation.Finish(nil, 1)
	phaseStart = time.Now()
	routeOperation := idx.progress.Start(indexprogress.PhaseEnrich, indexprogress.OperationEnrichRoutes, indexprogress.UnitOperations, 1, 0)
	if err := routeengine.Enrich(ctx, routeengine.Options{
		Graph: idx.graph, ModuleIndex: idx.prectx.ModuleIndex, RepositoryRoot: absRoot,
		RelativePaths: relPaths, RepoPrefix: idx.prectx.Repo.RepoPrefix,
		WorkspaceID: idx.prectx.Repo.WorkspaceID, RouteMapMode: idx.config.RouteMapMode,
		ProjectIDForRelPath: idx.projectIDForRelPathLanguage, ScopeIDForProject: idx.scopeIDForProject,
		Logger: idx.logger,
	}); err != nil {
		routeOperation.Finish(err, 0)
		return nil, fmt.Errorf("routemap enrichment: %w", err)
	}
	routeOperation.Finish(nil, 1)
	idx.logPhase("index.phase1_route_map", phaseStart)
	if resolve {
		phaseStart = time.Now()
		// Phase 2: enrich — deterministic import/module/alias graph enhancement
		enrichOperation := idx.progress.Start(indexprogress.PhaseEnrich, indexprogress.OperationEnrichGraph, indexprogress.UnitOperations, 1, 0)
		if err := idx.Phase2EnrichGraph(ctx); err != nil {
			enrichOperation.Finish(err, 0)
			return nil, fmt.Errorf("phase2 enrich: %w", err)
		}
		enrichOperation.Finish(nil, 1)
		idx.logPhase("index.phase2_enrich", phaseStart)
		phaseStart = time.Now()
		// Phase 3: resolver — UNRS resolution, cross-file derivation, contract matching
		resolveOperation := idx.progress.Start(indexprogress.PhaseResolve, indexprogress.OperationResolverPipeline, indexprogress.UnitOperations, 1, 0)
		phase3Report, err := idx.Phase3ResolveGraphReport(ctx)
		if err != nil {
			resolveOperation.Finish(err, 0)
			return nil, fmt.Errorf("phase3 resolve: %w", err)
		}
		res.ResolverPassCount = phase3Report.ResolverPassCount
		res.ResolverRun = phase3Report.ResolverRun
		res.ResolverPipelineDuration = phase3Report.ResolverPipelineDuration
		res.ContractMatchCount = phase3Report.ContractMatchCount
		res.ContractCrossRepoMatchCount = phase3Report.ContractCrossRepoMatches
		res.UnresolvedDataflowFacts = phase3Report.UnresolvedDataflowFacts
		res.UnresolvedDataflowEvidence = phase3Report.UnresolvedDataflowEvidence
		if err := idx.compactDiagnosticDetails(ctx, scope.RepositoryScope{
			WorkspaceID: idx.prectx.Repo.WorkspaceID,
			RepoPrefix:  idx.prectx.Repo.RepoPrefix,
		}); err != nil {
			resolveOperation.Finish(err, 1)
			return nil, fmt.Errorf("compact Value Flow diagnostic details: %w", err)
		}
		resolveOperation.Finish(nil, 1)
		idx.logPhase("index.phase3_resolver", phaseStart)
	}
	phaseStart = time.Now()
	publishOperation := idx.progress.Start(indexprogress.PhasePublish, indexprogress.OperationPublishGraph, indexprogress.UnitOperations, 1, 0)
	if err := idx.drainShadow(ctx, &swapRes, files, res); err != nil {
		publishOperation.Finish(err, 0)
		return nil, fmt.Errorf("drain shadow: %w", err)
	}
	publishOperation.Finish(nil, 1)
	auditOperation := idx.progress.Start(indexprogress.PhaseAudit, indexprogress.OperationAuditGraph, indexprogress.UnitOperations, 1, 0)
	if err := graph_store.AuditGraphContext(ctx, idx.graph); err != nil {
		auditOperation.Finish(err, 0)
		return nil, fmt.Errorf("final graph audit: %w", err)
	}
	auditOperation.Finish(nil, 1)
	idx.logPhase("index.drain_shadow", phaseStart)
	idx.logPhase("index.total", start)
	resolutionReportOperation := idx.progress.Start(indexprogress.PhaseAudit, indexprogress.OperationBuildResolutionReport, indexprogress.UnitOperations, 1, 0)
	res.Resolution, err = resolver.BuildResolutionReport(ctx, idx.graph)
	if err != nil {
		resolutionReportOperation.Finish(err, 0)
		return nil, fmt.Errorf("build resolution report: %w", err)
	}
	resolutionReportOperation.Finish(nil, 1)
	res.DurationMs = time.Since(start).Milliseconds()
	if !swapRes.MetadataCommitted {
		metadataOperation := idx.progress.Start(indexprogress.PhasePublish, indexprogress.OperationPersistMetadata, indexprogress.UnitOperations, 1, 0)
		if err := idx.persistIndexMetadata(ctx, files, res); err != nil {
			metadataOperation.Finish(err, 0)
			return nil, err
		}
		metadataOperation.Finish(nil, 1)
	}
	idx.indexCount.Add(1)
	return res, nil
}

// Close releases resources held by the indexer, including the parse pool and semantic enrichment manager
func (idx *Indexer) Close() error {
	idx.closeOnce.Do(func() {
		idx.closeMu.Lock()
		defer idx.closeMu.Unlock()
		idx.closed.Store(true)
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
		if idx.managePendingDataflow && idx.pendingDataflowStore != nil {
			if err := idx.pendingDataflowStore.Close(); err != nil {
				errs = append(errs, fmt.Errorf("pending dataflow store: %w", err))
			}
		}
		if len(errs) > 0 {
			idx.closeErr = fmt.Errorf("indexer close errors: %v", errs)
		}
	})
	return idx.closeErr
}

// beginIndex marks the start of an indexing operation and blocks resource release during shutdown.
func (idx *Indexer) beginIndex() error {
	idx.closeMu.RLock()
	if idx.closed.Load() {
		idx.closeMu.RUnlock()
		return fmt.Errorf("indexer is closed")
	}
	return nil
}

// endIndex releases the shutdown protection held by the indexing operation.
func (idx *Indexer) endIndex() {
	idx.closeMu.RUnlock()
}

// submitToParsePool submits one file while allowing concurrent indexing workers to share the pool.
func (idx *Indexer) submitToParsePool(relPath, language string, src []byte, pc *basetypes.ParserContext) (crashpool.Result, bool) {
	idx.parsePoolMu.RLock()
	defer idx.parsePoolMu.RUnlock()
	if idx.parsePool == nil {
		return crashpool.Result{}, false
	}
	return idx.parsePool.Submit(relPath, language, src, pc), true
}

// Graph returns the underlying graph store for inspection in tests.
func (idx *Indexer) Graph() graph_store.ContextGraphWriter { return idx.graph }

// ScopedGraph returns the repository-scoped graph view used by semantic consumers.
func (idx *Indexer) ScopedGraph() (memstore.ContextStore, error) {
	if idx == nil || idx.graph == nil || idx.prectx == nil {
		return nil, fmt.Errorf("indexer scoped graph is unavailable")
	}
	writer := graphboundary.NewScopedWriter(idx.graph, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID)
	return newSemanticStore(writer)
}
func (idx *Indexer) resetPendingDataflowFacts() error {
	if idx == nil || idx.pendingDataflowStore == nil {
		return nil
	}
	return idx.pendingDataflowStore.Reset()
}
func (idx *Indexer) addPendingDataflowFacts(ctx context.Context, facts []basetypes.DataflowFact) error {
	if len(facts) == 0 {
		return nil
	}
	if idx == nil || idx.pendingDataflowStore == nil {
		return fmt.Errorf("pending dataflow store is unavailable")
	}
	return idx.pendingDataflowStore.Append(ctx, facts)
}

// SemanticMgr returns the semantic enrichment manager for inspection in tests.
func (idx *Indexer) SemanticMgr() *semmgr.Manager { return idx.semanticMgr }

// PackageIndex returns the package name index for inspection in tests.
func (idx *Indexer) PackageIndex() *pkgindex.PackageIndex {
	return idx.prectx.PackageIndex
}
