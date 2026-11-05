// Package indexer provides a code indexing engine supporting both single-repo and multi-repo modes.
//
// MultiIndexer orchestrates concurrent indexing of multiple repositories into a shared graph, each with an independent repoPrefix identifier;
// repositories within the same workspace can resolve symbol references across repositories.
package indexer

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/indexer/internal/dataflow"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/contracts"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// RepoConfig configures indexing for a single repository in multi-repo mode.
type RepoConfig struct {
	Precontext *precontext.Context
	Config     IndexConfig
}

// MultiIndexer orchestrates indexing multiple repositories into a shared graph.
type MultiIndexer struct {
	graph                graph_store.ContextGraphWriter
	registry             *tsmgr.Registry
	logger               *slog.Logger
	pendingDataflowStore resolverpipeline.PendingDataflowStore
	workspaceIndex       map[string]map[string]struct{}
	crossWorkspaceDeps   map[string]map[string]struct{}
	mu                   sync.RWMutex
}

// NewMultiIndexer creates a multi-repo indexer backed by a shared graph.
func NewMultiIndexer(g graph_store.ContextGraphWriter, reg *tsmgr.Registry, logger *slog.Logger) *MultiIndexer {
	if logger == nil {
		logger = logging.Nop()
	}
	return &MultiIndexer{
		graph:                g,
		registry:             reg,
		logger:               logger,
		pendingDataflowStore: dataflow.NewStore(),
		workspaceIndex:       make(map[string]map[string]struct{}),
		crossWorkspaceDeps:   make(map[string]map[string]struct{}),
	}
}

// RegisterWorkspace registers a workspace and its member repos.
func (mi *MultiIndexer) RegisterWorkspace(workspaceID string, repoPrefixes []string) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	set := make(map[string]struct{}, len(repoPrefixes))
	for _, p := range repoPrefixes {
		set[p] = struct{}{}
	}
	mi.workspaceIndex[workspaceID] = set
}

// SetCrossWorkspaceDeps declares cross-workspace dependencies.
func (mi *MultiIndexer) SetCrossWorkspaceDeps(sourceWorkspace string, targetWorkspaces ...string) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	set := make(map[string]struct{}, len(targetWorkspaces))
	for _, w := range targetWorkspaces {
		set[w] = struct{}{}
	}
	mi.crossWorkspaceDeps[sourceWorkspace] = set
}

// WorkspaceRepos returns the repo prefixes belonging to a workspace.
func (mi *MultiIndexer) WorkspaceRepos(workspaceID string) []string {
	mi.mu.RLock()
	defer mi.mu.RUnlock()
	set := mi.workspaceIndex[workspaceID]
	if len(set) == 0 {
		return nil
	}
	repos := make([]string, 0, len(set))
	for r := range set {
		repos = append(repos, r)
	}
	return repos
}

// SameWorkspace reports whether two repo prefixes belong to the same workspace.
func (mi *MultiIndexer) SameWorkspace(repoA, repoB string) bool {
	mi.mu.RLock()
	defer mi.mu.RUnlock()
	for _, members := range mi.workspaceIndex {
		_, aOK := members[repoA]
		_, bOK := members[repoB]
		if aOK && bOK {
			return true
		}
	}
	return false
}

// CanCrossWorkspace reports whether srcWorkspace can resolve to dstWorkspace.
func (mi *MultiIndexer) CanCrossWorkspace(srcWorkspace, dstWorkspace string) bool {
	if srcWorkspace == dstWorkspace {
		return true
	}
	mi.mu.RLock()
	defer mi.mu.RUnlock()
	deps := mi.crossWorkspaceDeps[srcWorkspace]
	_, ok := deps[dstWorkspace]
	return ok
}

// IndexAll indexes all configured repositories into the shared graph.
func (mi *MultiIndexer) IndexAll(ctx context.Context, repos []RepoConfig) (*MultiIndexResult, error) {
	start := time.Now()
	res := &MultiIndexResult{}
	if err := mi.pendingDataflowStore.Reset(); err != nil {
		return res, fmt.Errorf("reset pending dataflow: %w", err)
	}
	defer func() { _ = mi.pendingDataflowStore.Reset() }()
	if err := requireRepoPrecontexts(repos); err != nil {
		return res, err
	}
	if err := requireConsistentCallableFallback(repos); err != nil {
		return res, err
	}
	mi.phase0MultiRepo(repos)
	byWorkspace := mi.groupByWorkspace(repos)
	var wg sync.WaitGroup
	// A workspace worker can report one error for each repository, so the
	// channel must hold repository-level errors rather than workspace-level
	// errors. Otherwise wg.Wait below can deadlock before the channel is read.
	errCh := make(chan error, len(repos))
	resultCh := make(chan *multiRepoResult, len(repos))
	for workspaceID, workspaceRepos := range byWorkspace {
		wg.Add(1)
		go func(wsID string, wsRepos []RepoConfig) {
			defer wg.Done()
			for _, rc := range wsRepos {
				repoRes, err := mi.indexSingleRepoLocal(ctx, rc)
				if err != nil {
					errCh <- fmt.Errorf("index repo %s: %w", repoPrefixOf(rc), err)
					continue
				}
				resultCh <- repoRes
			}
		}(workspaceID, workspaceRepos)
	}
	wg.Wait()
	close(errCh)
	close(resultCh)
	for err := range errCh {
		res.Errors = append(res.Errors, err)
	}
	var indexed []*multiRepoResult
	for r := range resultCh {
		indexed = append(indexed, r)
		res.RepoResults = append(res.RepoResults, r.result)
		res.TotalNodes += r.result.NodeCount
		res.TotalEdges += r.result.EdgeCount
		res.TotalFiles += r.result.FileCount
	}
	for _, repo := range indexed {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if err := repo.indexer.Phase2EnrichGraph(ctx); err != nil {
			return res, fmt.Errorf("phase2 enrich %s: %w", repo.indexer.repoPrefix, err)
		}
	}
	beforeCrossRepo, err := mi.countCrossRepoEdges(ctx)
	if err != nil {
		return res, err
	}
	global, err := mi.runGlobalResolve(ctx, repos, len(repos) > 0 && !repos[0].Config.EnableStdlibCallableFallback)
	if err != nil {
		return res, err
	}
	res.ResolverPassCount = len(global.Passes)
	res.ResolverRun = global.Resolution
	res.ResolverPipelineDuration = global.PipelineDuration
	afterCrossRepo, err := mi.countCrossRepoEdges(ctx)
	if err != nil {
		return res, err
	}
	res.CrossRepoResolved = afterCrossRepo - beforeCrossRepo
	res.UnresolvedDataflowFacts, res.UnresolvedDataflowEvidence, err = finalizePendingDataflowStore(ctx, mi.pendingDataflowStore)
	if err != nil {
		return res, fmt.Errorf("finalize pending dataflow: %w", err)
	}
	semanticChanged := false
	for _, repo := range indexed {
		changed, err := repo.indexer.runSemanticEnrichment(ctx, repo.indexer.prectx.Repo)
		if err != nil {
			return res, fmt.Errorf("semantic enrichment %s: %w", repo.indexer.repoPrefix, err)
		}
		if changed {
			semanticChanged = true
		}
	}
	if semanticChanged {
		postSemantic, err := mi.runGlobalResolve(ctx, repos, len(repos) > 0 && !repos[0].Config.EnableStdlibCallableFallback)
		if err != nil {
			return res, fmt.Errorf("post-semantic global resolve: %w", err)
		}
		res.ResolverPassCount += len(postSemantic.Passes)
		res.ResolverRun = postSemantic.Resolution
		res.ResolverPipelineDuration += postSemantic.PipelineDuration
	}
	for _, repo := range indexed {
		contractResult, err := resolverpipeline.ResolveContracts(resolverpipeline.ContractInput{
			Context: ctx,
			Graph:   mi.graph, RepoPrefix: repo.indexer.repoPrefix, RootPath: repo.indexer.rootPath,
		})
		if err != nil {
			return res, err
		}
		repo.result.ResolverPassCount = 0
		repo.result.ContractMatchCount = len(contractResult.Matched)
		repo.result.ContractCrossRepoMatchCount = countCrossRepoContracts(contractResult)
		res.ContractMatchCount += repo.result.ContractMatchCount
		res.ContractCrossRepoMatchCount += repo.result.ContractCrossRepoMatchCount
	}
	res.CrossRepoContracts, err = mi.resolveGlobalContracts(ctx)
	if err != nil {
		return res, err
	}
	if err := graph_store.AuditGraphContext(ctx, mi.graph); err != nil {
		return res, err
	}
	for _, repo := range indexed {
		_ = repo.indexer.Close()
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// resolveGlobalContracts matches cross-repo contracts within the same workspace on the shared graph.
func (mi *MultiIndexer) resolveGlobalContracts(ctx context.Context) (int, error) {
	coordinator, ok := mi.graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return 0, graph_store.ErrContextReaderUnavailable
	}
	release, err := coordinator.AcquireResolution(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	result, err := contracts.Resolve(mi.graph, contracts.Options{Context: ctx})
	if err != nil {
		return 0, err
	}
	count := 0
	for _, link := range result.Matched {
		if link.CrossRepo {
			count++
		}
	}
	return count, nil
}

// IndexSingle indexes a single repository.
func (mi *MultiIndexer) IndexSingle(ctx context.Context, repo RepoConfig) (*IndexResult, error) {
	return mi.indexSingleRepo(ctx, repo)
}
func (mi *MultiIndexer) indexSingleRepo(ctx context.Context, repo RepoConfig) (*IndexResult, error) {
	pc := repo.Precontext
	if pc == nil {
		return nil, fmt.Errorf("missing precontext")
	}
	repoPrefix := pc.Repo.RepoPrefix
	cfg := repo.Config
	cfg.RepoPrefix = repoPrefix
	cfg.WorkspaceID = pc.Repo.WorkspaceID
	idx, err := New(mi.graph, mi.registry, cfg, mi.logger)
	if err != nil {
		return nil, fmt.Errorf("create indexer for %s: %w", repoPrefix, err)
	}
	defer idx.Close()
	// Wire workspace membership for cross-repo resolution.
	idx.workspaceFn = func(repoPrefix string) string {
		return mi.workspaceForRepo(repoPrefix)
	}
	return idx.IndexPrecontext(ctx, pc)
}

// multiRepoResult keeps the live indexer until shared graph resolution finishes.
type multiRepoResult struct {
	indexer *Indexer
	result  *IndexResult
}

// indexSingleRepoLocal builds one repository graph without repeating global resolver passes.
func (mi *MultiIndexer) indexSingleRepoLocal(ctx context.Context, repo RepoConfig) (*multiRepoResult, error) {
	pc := repo.Precontext
	if pc == nil {
		return nil, fmt.Errorf("missing precontext")
	}
	cfg := repo.Config
	cfg.RepoPrefix = pc.Repo.RepoPrefix
	cfg.WorkspaceID = pc.Repo.WorkspaceID
	idx, err := New(mi.graph, mi.registry, cfg, mi.logger)
	if err != nil {
		return nil, fmt.Errorf("create indexer for %s: %w", repoPrefixOf(repo), err)
	}
	idx.workspaceFn = func(repoPrefix string) string { return mi.workspaceForRepo(repoPrefix) }
	idx.pendingDataflowStore = mi.pendingDataflowStore
	idx.managePendingDataflow = false
	result, err := idx.indexPrecontext(ctx, pc, false)
	if err != nil {
		_ = idx.Close()
		return nil, err
	}
	return &multiRepoResult{indexer: idx, result: result}, nil
}
func (mi *MultiIndexer) phase0MultiRepo(repos []RepoConfig) {
	for _, rc := range repos {
		pc := rc.Precontext
		if pc == nil {
			continue
		}
		repoPrefix := pc.Repo.RepoPrefix
		if pc.Repo.WorkspaceID == "" && repoPrefix != "" {
			mi.mu.Lock()
			if _, exists := mi.workspaceIndex[repoPrefix]; !exists {
				mi.workspaceIndex[repoPrefix] = map[string]struct{}{
					repoPrefix: {},
				}
			}
			mi.mu.Unlock()
		}
	}
}
func (mi *MultiIndexer) groupByWorkspace(repos []RepoConfig) map[string][]RepoConfig {
	mi.mu.RLock()
	defer mi.mu.RUnlock()
	grouped := make(map[string][]RepoConfig)
	for _, r := range repos {
		ws := ""
		if r.Precontext != nil {
			ws = r.Precontext.Repo.WorkspaceID
		}
		if ws == "" {
			ws = repoPrefixOf(r)
		}
		if ws == "" {
			ws = "__ungrouped__"
		}
		grouped[ws] = append(grouped[ws], r)
	}
	return grouped
}

// requireRepoPrecontexts validates that all multi-repo indexing configs carry a Phase0 context.
func requireRepoPrecontexts(repos []RepoConfig) error {
	for i, repo := range repos {
		if repo.Precontext == nil {
			return fmt.Errorf("repo config %d missing precontext", i)
		}
	}
	return nil
}

// requireConsistentCallableFallback prevents one global pass from changing per-repository policy.
func requireConsistentCallableFallback(repos []RepoConfig) error {
	if len(repos) < 2 {
		return nil
	}
	enabled := repos[0].Config.EnableStdlibCallableFallback
	for i := 1; i < len(repos); i++ {
		if repos[i].Config.EnableStdlibCallableFallback != enabled {
			return fmt.Errorf("repo config %d has inconsistent callable fallback policy", i)
		}
	}
	return nil
}

// repoPrefixOf reads the repository prefix from the Phase0 context.
func repoPrefixOf(repo RepoConfig) string {
	if repo.Precontext == nil {
		return ""
	}
	return repo.Precontext.Repo.RepoPrefix
}

// runGlobalResolve retains each repository's caller-owned location limits in the shared graph.
func (mi *MultiIndexer) runGlobalResolve(ctx context.Context, repos []RepoConfig, disableStdlibCallableFallback bool) (resolverpipeline.Result, error) {
	return resolverpipeline.Run(resolverpipeline.Input{
		Context:                       ctx,
		Graph:                         mi.graph,
		PendingDataflow:               mi.pendingDataflowStore,
		DisableStdlibCallableFallback: disableStdlibCallableFallback,
		LocationLimits:                repositoryLocationLimits(ctx, repos, mi.graph),
		AsyncLimits:                   repositoryAsyncLimits(ctx, repos, mi.graph),
		WorkspaceMembership: func(repoPrefix string) string {
			return mi.workspaceForRepo(repoPrefix)
		},
		Logger: mi.logger,
	})
}

// countCrossRepoEdges counts concrete edges whose endpoints belong to different repositories.
func (mi *MultiIndexer) countCrossRepoEdges(ctx context.Context) (int, error) {
	count := 0
	edges, err := graph_store.ReadAllEdgesStrict(ctx, mi.graph)
	if err != nil {
		return 0, err
	}
	for _, edge := range edges {
		if edge == nil || edge.To == "" || repoutils.IsUnresolvedTarget(edge.To) {
			continue
		}
		from, err := graph_store.ReadNodeStrict(ctx, mi.graph, edge.From)
		if err != nil {
			return 0, err
		}
		target, err := graph_store.ReadNodeStrict(ctx, mi.graph, edge.To)
		if err != nil {
			return 0, err
		}
		if from != nil && target != nil && from.RepoPrefix != "" && target.RepoPrefix != "" && from.RepoPrefix != target.RepoPrefix {
			count++
		}
	}
	return count, nil
}
func (mi *MultiIndexer) workspaceForRepo(repoPrefix string) string {
	mi.mu.RLock()
	defer mi.mu.RUnlock()
	for wsID, members := range mi.workspaceIndex {
		if _, ok := members[repoPrefix]; ok {
			return wsID
		}
	}
	return ""
}

// Graph returns the shared graph store.
func (mi *MultiIndexer) Graph() graph_store.ContextGraphWriter { return mi.graph }

// MultiIndexResult holds the result of a multi-repo indexing operation.
type MultiIndexResult struct {
	RepoResults                 []*IndexResult
	TotalNodes                  int
	TotalEdges                  int
	TotalFiles                  int
	CrossRepoResolved           int
	CrossRepoContracts          int
	DurationMs                  int64
	Errors                      []error
	ResolverPassCount           int
	ResolverRun                 resolver.ResolutionMetrics
	ResolverPipelineDuration    time.Duration
	ContractMatchCount          int
	ContractCrossRepoMatchCount int
	UnresolvedDataflowFacts     int
	UnresolvedDataflowEvidence  []PendingDataflowEvidence
}

func combineMultiIndexResult(result *MultiIndexResult, repoPrefix string) *IndexResult {
	combined := &IndexResult{RepoPrefix: repoPrefix}
	if result == nil {
		return combined
	}
	combined.ResolverRun = result.ResolverRun
	combined.ResolverPipelineDuration = result.ResolverPipelineDuration
	for _, repoResult := range result.RepoResults {
		combined.NodeCount += repoResult.NodeCount
		combined.EdgeCount += repoResult.EdgeCount
		combined.FileCount += repoResult.FileCount
		combined.FailedFiles = append(combined.FailedFiles, repoResult.FailedFiles...)
		combined.QuarantinedFiles += repoResult.QuarantinedFiles
		combined.SkippedFiles += repoResult.SkippedFiles
		combined.Errors = append(combined.Errors, repoResult.Errors...)
		combined.Quality.Merge(repoResult.Quality)
		combined.ResolverPassCount += repoResult.ResolverPassCount
		combined.ContractMatchCount += repoResult.ContractMatchCount
		combined.ContractCrossRepoMatchCount += repoResult.ContractCrossRepoMatchCount
		combined.UnresolvedDataflowFacts += repoResult.UnresolvedDataflowFacts
		if len(repoResult.UnresolvedDataflowEvidence) > 0 && len(combined.UnresolvedDataflowEvidence) < maxUnresolvedDataflowEvidence {
			remaining := maxUnresolvedDataflowEvidence - len(combined.UnresolvedDataflowEvidence)
			if remaining > len(repoResult.UnresolvedDataflowEvidence) {
				remaining = len(repoResult.UnresolvedDataflowEvidence)
			}
			combined.UnresolvedDataflowEvidence = append(combined.UnresolvedDataflowEvidence, repoResult.UnresolvedDataflowEvidence[:remaining]...)
		}
		combined.ContextContractRebuilt = combined.ContextContractRebuilt || repoResult.ContextContractRebuilt
		combined.ScopeRepairStats.Add(repoResult.ScopeRepairStats)
		combined.Resolution.Merge(repoResult.Resolution)
	}
	combined.DurationMs = result.DurationMs
	combined.UnresolvedDataflowFacts = result.UnresolvedDataflowFacts
	combined.UnresolvedDataflowEvidence = append(combined.UnresolvedDataflowEvidence[:0], result.UnresolvedDataflowEvidence...)
	return combined
}
