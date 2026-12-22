package indexer

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/dataflow"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	routeengine "github.com/winezer0/codeindex/indexer/internal/routemap"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/scope"
)

// ReindexFilesContext stages the changed files and their exact dependents in
// an isolated graph, runs enrichment and resolution there, and publishes the
// completed repository snapshot atomically. A parse or resolver failure leaves
// the published graph untouched.
func (idx *Indexer) ReindexFilesContext(ctx context.Context, absRoot string, files []string) (_ *IndexResult, retErr error) {
	return idx.reindexFilesContext(ctx, absRoot, files, nil, nil)
}

func (idx *Indexer) reindexFilesContext(ctx context.Context, absRoot string, files []string, currentContext *loadedIncrementalContext, currentWalk *sourcewalk.Result) (_ *IndexResult, retErr error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if idx == nil || idx.graph == nil || idx.prectx == nil {
		return nil, fmt.Errorf("incremental reindex requires an initialized indexer")
	}
	if err := idx.beginIndex(); err != nil {
		return nil, err
	}
	defer idx.endIndex()
	if absRoot == "" {
		absRoot = idx.rootPath
	}
	paths, err := incremental.NormalizeInvalidationPaths(absRoot, files)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return &IndexResult{RepoPrefix: idx.repoPrefix}, nil
	}
	manifests := cargoManifestPaths(paths)
	var refreshed *loadedIncrementalContext
	walkContext := idx.prectx
	if len(manifests) > 0 {
		refreshed = currentContext
		if refreshed == nil {
			refreshed, err = idx.loadIncrementalContext(ctx, absRoot)
			if err != nil {
				return nil, err
			}
		}
		walkContext = refreshed.precontext
	}
	var walked sourcewalk.Result
	if currentWalk != nil {
		walked = *currentWalk
	} else {
		walked, err = sourcewalk.Walk(ctx, sourcewalk.Options{
			RootPath: absRoot, MaxFileSize: idx.config.MaxFileSize,
			ExclusionPolicy: walkContext.ExclusionPolicy, Detector: idx.transforms,
		})
		if err != nil {
			return nil, fmt.Errorf("walk incremental repository: %w", err)
		}
	}
	affectedInputs := append([]string(nil), paths...)
	if refreshed != nil {
		packageSources, err := rustCargoPackageSources(absRoot, manifests, []*precontext.Context{idx.prectx, refreshed.precontext}, walked.Files)
		if err != nil {
			return nil, fmt.Errorf("expand changed Cargo package sources: %w", err)
		}
		affectedInputs = append(affectedInputs, packageSources...)
	}
	if validator, ok := idx.graph.(graph_store.ContextAnalysisContractValidator); ok {
		if err := validator.ValidateAnalysisContractContext(ctx); err != nil {
			return nil, fmt.Errorf("incremental reindex requires a full rebuild because the analysis contract is unavailable or stale: %w", err)
		}
	}
	affected, err := idx.ExpandIncrementalDependentsContext(ctx, absRoot, affectedInputs)
	if err != nil {
		return nil, fmt.Errorf("expand incremental dependents: %w", err)
	}
	stage, err := incremental.CloneGraph(ctx, idx.graph)
	if err != nil {
		return nil, fmt.Errorf("clone graph for incremental staging: %w", err)
	}
	stageIdx := idx.stagingIndexer(stage)
	defer func() { retErr = errors.Join(retErr, stageIdx.pendingDataflowStore.Close()) }()
	if _, err := stageIdx.InvalidateFilesContext(ctx, absRoot, affected); err != nil {
		return nil, fmt.Errorf("stage file invalidation: %w", err)
	}
	if refreshed != nil {
		stageIdx.applyIncrementalContext(refreshed)
	}
	parsePaths, err := indexableAffectedPaths(absRoot, affected, walked.Files)
	if err != nil {
		return nil, err
	}
	result := &IndexResult{RepoPrefix: idx.repoPrefix}
	stageIdx.parseFileBatch(ctx, absRoot, parsePaths, result)
	if len(result.FailedFiles) > 0 || result.QuarantinedFiles > 0 {
		return nil, fmt.Errorf("incremental parse failed for %d file(s): %v", len(result.FailedFiles)+result.QuarantinedFiles, result.Errors)
	}
	if err := routeengine.Enrich(ctx, routeengine.Options{
		Graph: stageIdx.graph, ModuleIndex: stageIdx.prectx.ModuleIndex, RepositoryRoot: absRoot,
		RelativePaths: parsePaths, RepoPrefix: stageIdx.prectx.Repo.RepoPrefix,
		WorkspaceID: stageIdx.prectx.Repo.WorkspaceID, RouteMapMode: stageIdx.config.RouteMapMode,
		ProjectIDForRelPath: stageIdx.projectIDForRelPathLanguage, ScopeIDForProject: stageIdx.scopeIDForProject,
		Logger: stageIdx.logger,
	}); err != nil {
		return nil, fmt.Errorf("incremental routemap enrichment: %w", err)
	}
	if err := stageIdx.Phase2EnrichGraph(ctx); err != nil {
		return nil, fmt.Errorf("incremental enrichment: %w", err)
	}
	report, err := stageIdx.Phase3ResolveGraphReport(ctx)
	if err != nil {
		return nil, fmt.Errorf("incremental resolver: %w", err)
	}
	result.ResolverPassCount = report.ResolverPassCount
	result.ResolverRun = report.ResolverRun
	result.ResolverPipelineDuration = report.ResolverPipelineDuration
	result.ContractMatchCount = report.ContractMatchCount
	result.ContractCrossRepoMatchCount = report.ContractCrossRepoMatches
	if err := stageIdx.compactDiagnosticDetails(ctx, scope.RepositoryScope{
		WorkspaceID: stageIdx.prectx.Repo.WorkspaceID,
		RepoPrefix:  stageIdx.prectx.Repo.RepoPrefix,
	}); err != nil {
		return nil, fmt.Errorf("compact incremental Value Flow diagnostic details: %w", err)
	}
	sidecars, err := stage.SidecarSnapshotContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshot incremental sidecars: %w", err)
	}
	if reader, ok := idx.graph.(graph_store.ContextSidecarSnapshotReader); ok {
		original, err := reader.SidecarSnapshotContext(ctx)
		if err != nil {
			return nil, fmt.Errorf("snapshot original sidecars: %w", err)
		}
		sidecars, err = incremental.MergeSidecars(ctx, stage, sidecars, original, affected)
		if err != nil {
			return nil, fmt.Errorf("merge incremental sidecars: %w", err)
		}
		if _, ok := idx.graph.(*graph_memory.Graph); ok {
			if err := stage.ApplySidecarSnapshotContext(ctx, sidecars); err != nil {
				return nil, fmt.Errorf("restore incremental sidecars: %w", err)
			}
		}
	}
	resolution, err := resolver.BuildResolutionReport(ctx, stage)
	if err != nil {
		return nil, fmt.Errorf("build incremental resolution report: %w", err)
	}
	publication := idx.shadowManager()
	publication.RepoPrefix = stageIdx.repoPrefix
	publication.WorkspaceID = stageIdx.workspaceID
	publication.BuildMetadata = func(buildCtx context.Context, files []sourcewalk.WalkedFile, graph graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
		return stageIdx.buildIndexMetadata(buildCtx, files, result, graph)
	}
	if err := publication.PublishGraph(ctx, stage, walked.Files, sidecars); err != nil {
		return nil, fmt.Errorf("publish incremental graph: %w", err)
	}
	if refreshed != nil {
		idx.applyIncrementalContext(refreshed)
	}
	idx.resolver = stageIdx.resolver
	idx.resolver.SetGraph(idx.graph)
	result.Resolution = resolution
	return result, nil
}

// indexableAffectedPaths restricts reparsing to the authoritative source walk.
func indexableAffectedPaths(root string, affected []string, files []sourcewalk.WalkedFile) ([]string, error) {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	eligible, err := incremental.NormalizeInvalidationPaths(root, paths)
	if err != nil {
		return nil, fmt.Errorf("normalize indexable incremental files: %w", err)
	}
	changed := make(map[string]bool, len(affected))
	for _, path := range affected {
		changed[path] = true
	}
	selected := make([]string, 0, len(affected))
	for _, path := range eligible {
		if changed[path] {
			selected = append(selected, path)
		}
	}
	return selected, nil
}

// stagingIndexer isolates graph and pending dataflow state during publication.
func (idx *Indexer) stagingIndexer(stage *graph_memory.Graph) *Indexer {
	stageResolver := resolver.New(stage)
	stageResolver.SetWorkspaceMembership(idx.workspaceFn)
	return &Indexer{
		pendingDataflowStore: dataflow.NewStore(),
		graph:                stage,
		registry:             idx.registry,
		resolver:             stageResolver,
		config:               idx.config,
		transforms:           idx.transforms,
		repoPrefix:           idx.repoPrefix,
		workspaceID:          idx.workspaceID,
		logger:               idx.logger,
		parsePool:            idx.parsePool,
		parseQuar:            idx.parseQuar,
		prectx:               idx.prectx,
		workspaceFn:          idx.workspaceFn,
		semanticMgr:          idx.semanticMgr,
		rootPath:             idx.rootPath,
		importNames:          idx.importNames,
	}
}
