// Package indexer 提供代码索引引擎，支持单仓库和多仓库模式。
//
// MultiIndexer 编排多个仓库并发写入同一 graph，每个仓库有独立的 repoPrefix 标识，
// 同一 workspace 内的仓库可以跨仓库解析符号引用。
package indexer

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/winezer0/codeindex/enrich/importlink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/crossrepo"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// RepoConfig configures indexing for a single repository in multi-repo mode.
type RepoConfig struct {
	RootPath    string
	RepoPrefix  string
	WorkspaceID string
	Config      IndexConfig
}

// MultiIndexer orchestrates indexing multiple repositories into a shared graph.
type MultiIndexer struct {
	graph              graph_store.Store
	registry           *tsmgr.Registry
	logger             *zap.Logger
	workspaceIndex     map[string]map[string]struct{}
	crossWorkspaceDeps map[string]map[string]struct{}
	mu                 sync.RWMutex
}

// NewMultiIndexer creates a multi-repo indexer backed by a shared graph.
func NewMultiIndexer(g graph_store.Store, reg *tsmgr.Registry, logger *zap.Logger) *MultiIndexer {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &MultiIndexer{
		graph:              g,
		registry:           reg,
		logger:             logger,
		workspaceIndex:     make(map[string]map[string]struct{}),
		crossWorkspaceDeps: make(map[string]map[string]struct{}),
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

	mi.phase0MultiRepo(repos)
	byWorkspace := mi.groupByWorkspace(repos)

	var wg sync.WaitGroup
	errCh := make(chan error, len(byWorkspace))
	resultCh := make(chan *IndexResult, len(repos))

	for workspaceID, workspaceRepos := range byWorkspace {
		wg.Add(1)
		go func(wsID string, wsRepos []RepoConfig) {
			defer wg.Done()
			for _, rc := range wsRepos {
				repoRes, err := mi.indexSingleRepo(ctx, rc)
				if err != nil {
					errCh <- fmt.Errorf("index repo %s: %w", rc.RepoPrefix, err)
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
	for r := range resultCh {
		res.RepoResults = append(res.RepoResults, r)
		res.TotalNodes += r.NodeCount
		res.TotalEdges += r.EdgeCount
		res.TotalFiles += r.FileCount
		res.TotalEntryPoints += r.EntryPointCount
	}

	res.CrossRepoResolved = mi.runGlobalCrossRepoResolve()
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// IndexSingle indexes a single repository.
func (mi *MultiIndexer) IndexSingle(ctx context.Context, repo RepoConfig) (*IndexResult, error) {
	return mi.indexSingleRepo(ctx, repo)
}

func (mi *MultiIndexer) indexSingleRepo(ctx context.Context, repo RepoConfig) (*IndexResult, error) {
	cfg := repo.Config
	cfg.RepoPrefix = repo.RepoPrefix
	cfg.WorkspaceID = repo.WorkspaceID

	idx, err := New(mi.graph, mi.registry, cfg, mi.logger)
	if err != nil {
		return nil, fmt.Errorf("create indexer for %s: %w", repo.RepoPrefix, err)
	}
	defer idx.Close()

	// Wire workspace membership for cross-repo resolution.
	idx.workspaceFn = func(repoPrefix string) string {
		return mi.workspaceForRepo(repoPrefix)
	}
	return idx.IndexCtx(ctx, repo.RootPath)
}

func (mi *MultiIndexer) phase0MultiRepo(repos []RepoConfig) {
	for _, rc := range repos {
		if rc.WorkspaceID == "" && rc.RepoPrefix != "" {
			mi.mu.Lock()
			if _, exists := mi.workspaceIndex[rc.RepoPrefix]; !exists {
				mi.workspaceIndex[rc.RepoPrefix] = map[string]struct{}{
					rc.RepoPrefix: {},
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
		ws := r.WorkspaceID
		if ws == "" {
			ws = r.RepoPrefix
		}
		if ws == "" {
			ws = "__ungrouped__"
		}
		grouped[ws] = append(grouped[ws], r)
	}
	return grouped
}

func (mi *MultiIndexer) runGlobalCrossRepoResolve() int {
	total := 0
	g := mi.graph
	// Phase 2 enrich: import path resolution for cross-repo edges.
	total += importlink.ResolveRelativeImports(g)
	total += importlink.ResolveFileImports(g)
	total += importlink.ResolveNPMImports(g)
	total += importlink.ResolveWorkspaceImports(g)
	total += importlink.ResolveGoModuleImports(g)
	total += importlink.ResolveExternalImports(g)

	// Phase 3 resolver: UNRS resolution, inference, binding,
	// external calls, builtins, speculative dispatch, and guard.
	r := resolver.New(g)
	r.SetWorkspaceMembership(func(repoPrefix string) string {
		return mi.workspaceForRepo(repoPrefix)
	})
	total += r.ResolveAll()
	total += r.InferImplements()
	total += r.InferOverrides()
	total += r.BindBareNames()
	total += r.RebindReceivers()
	total += r.SynthesizeExternalCalls()
	total += passes.ResolveLanguageBuiltins(g)
	// Cross-repo: directory index, module index, scoped candidates.
	cr := crossrepo.NewCrossRepoResolver(g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string {
		return mi.workspaceForRepo(repoPrefix)
	})
	total += cr.ResolveAll()
	// Speculative dispatch + guard after cross-repo resolution.
	total += r.ResolveSpeculativeDispatch()
	total += passes.GuardCrossPackageCalls(g)
	return total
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
func (mi *MultiIndexer) Graph() graph_store.Store { return mi.graph }

// MultiIndexResult holds the result of a multi-repo indexing operation.
type MultiIndexResult struct {
	RepoResults       []*IndexResult
	TotalNodes        int
	TotalEdges        int
	TotalFiles        int
	TotalEntryPoints  int
	CrossRepoResolved int
	DurationMs        int64
	Errors            []error
}

var _ = basetypes.KindFile
