package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ReindexFilesContext stages the changed files and their exact dependents in
// an isolated graph, runs enrichment and resolution there, and publishes the
// completed repository snapshot atomically. A parse or resolver failure leaves
// the published graph untouched.
func (idx *Indexer) ReindexFilesContext(ctx context.Context, absRoot string, files []string) (*IndexResult, error) {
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
	paths, err := normalizeInvalidationPaths(absRoot, files)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return &IndexResult{RepoPrefix: idx.repoPrefix}, nil
	}
	if validator, ok := idx.graph.(graph_store.ContextAnalysisContractValidator); ok {
		if err := validator.ValidateAnalysisContractContext(ctx); err != nil {
			return nil, fmt.Errorf("incremental reindex requires a full rebuild because the analysis contract is unavailable or stale: %w", err)
		}
	}
	affected, err := idx.ExpandIncrementalDependentsContext(ctx, absRoot, paths)
	if err != nil {
		return nil, fmt.Errorf("expand incremental dependents: %w", err)
	}
	stage, err := idx.cloneIncrementalGraph(ctx)
	if err != nil {
		return nil, fmt.Errorf("clone graph for incremental staging: %w", err)
	}
	stageIdx := idx.stagingIndexer(stage)
	if _, err := stageIdx.InvalidateFilesContext(ctx, absRoot, affected); err != nil {
		return nil, fmt.Errorf("stage file invalidation: %w", err)
	}
	parsePaths, err := existingIncrementalFiles(absRoot, affected)
	if err != nil {
		return nil, fmt.Errorf("inspect incremental files: %w", err)
	}
	result := &IndexResult{RepoPrefix: idx.repoPrefix}
	stageIdx.parseFileBatch(ctx, absRoot, parsePaths, result)
	if len(result.FailedFiles) > 0 || result.QuarantinedFiles > 0 {
		return nil, fmt.Errorf("incremental parse failed for %d file(s)", len(result.FailedFiles)+result.QuarantinedFiles)
	}
	if err := stageIdx.enrichRouteMap(ctx, absRoot, parsePaths); err != nil {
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
	walked, err := idx.walkRepoContext(ctx, absRoot)
	if err != nil {
		return nil, fmt.Errorf("walk incremental repository: %w", err)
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
		sidecars, err = mergeIncrementalSidecars(ctx, stage, sidecars, original, paths)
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
	if err := idx.publishIncrementalGraph(ctx, stage, walked.files, sidecars); err != nil {
		return nil, fmt.Errorf("publish incremental graph: %w", err)
	}
	idx.resolver = stageIdx.resolver
	result.Resolution = resolution
	return result, nil
}
func (idx *Indexer) cloneIncrementalGraph(ctx context.Context) (*graph_memory.Graph, error) {
	if source, ok := idx.graph.(*graph_memory.Graph); ok {
		return source.CloneContext(ctx)
	}
	var nodes []*basetypes.Node
	var edges []*basetypes.Edge
	var err error
	if snapshotReader, ok := idx.graph.(graph_store.ContextProjectionSnapshotReader); ok {
		nodes, edges, err = snapshotReader.ProjectionInputsContext(ctx)
	} else {
		nodes, err = graph_store.ReadAllNodesStrict(ctx, idx.graph)
		if err == nil {
			edges, err = graph_store.ReadAllEdgesStrict(ctx, idx.graph)
		}
	}
	if err != nil {
		return nil, err
	}
	stage := graph_memory.New()
	if registry, ok := idx.graph.(graph_store.ScopeRegistry); ok {
		scopes, err := registry.ListScopesContext(ctx, scope.ScopeFilter{})
		if err != nil {
			return nil, err
		}
		for _, value := range scopes {
			if err := stage.RegisterScopeContext(ctx, value); err != nil {
				return nil, err
			}
		}
	}
	clonedNodes := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		clonedNodes = append(clonedNodes, graph_store.CloneNode(node))
	}
	clonedEdges := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		clonedEdges = append(clonedEdges, graph_store.CloneEdge(edge))
	}
	if err := stage.AddBatchContext(ctx, clonedNodes, clonedEdges); err != nil {
		return nil, err
	}
	if reader, ok := idx.graph.(graph_store.ContextSidecarSnapshotReader); ok {
		snapshot, err := reader.SidecarSnapshotContext(ctx)
		if err != nil {
			return nil, err
		}
		if err := stage.ApplySidecarSnapshotContext(ctx, snapshot); err != nil {
			return nil, err
		}
	}
	reader, ok := idx.graph.(graph_store.ScopedImportBindingSnapshotReader)
	if !ok {
		return stage, nil
	}
	if registry, ok := idx.graph.(graph_store.ScopeRegistry); ok {
		scopes, err := registry.ListScopesContext(ctx, scope.ScopeFilter{})
		if err != nil {
			return nil, err
		}
		for _, codeScope := range scopes {
			bindings, err := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
			if err != nil {
				return nil, err
			}
			for _, binding := range bindings {
				if err := stage.UpsertImportBindingsInScopeContext(ctx, []graph_store.ImportBinding{binding}); err != nil {
					return nil, err
				}
			}
		}
	}
	return stage, nil
}
func (idx *Indexer) stagingIndexer(stage *graph_memory.Graph) *Indexer {
	stageResolver := resolver.New(stage)
	stageResolver.SetWorkspaceMembership(idx.workspaceFn)
	return &Indexer{
		graph:       stage,
		registry:    idx.registry,
		resolver:    stageResolver,
		config:      idx.config,
		transforms:  idx.transforms,
		repoPrefix:  idx.repoPrefix,
		workspaceID: idx.workspaceID,
		logger:      idx.logger,
		parsePool:   idx.parsePool,
		parseQuar:   idx.parseQuar,
		prectx:      idx.prectx,
		workspaceFn: idx.workspaceFn,
		semanticMgr: idx.semanticMgr,
		rootPath:    idx.rootPath,
		importNames: idx.importNames,
	}
}
func (idx *Indexer) publishIncrementalGraph(ctx context.Context, stage *graph_memory.Graph, files []walkedFile, sidecars graph_store.SidecarSnapshot) error {
	if target, ok := idx.graph.(*graph_memory.Graph); ok {
		return target.ReplaceFromContext(ctx, stage)
	}
	var err error
	sidecars, err = repositorySidecarSnapshot(ctx, stage, sidecars, idx.workspaceID, idx.repoPrefix)
	if err != nil {
		return fmt.Errorf("filter repository sidecars: %w", err)
	}
	loader, ok := idx.graph.(graph_store.ShadowLoadCapable)
	if !ok {
		return fmt.Errorf("backend does not support atomic snapshot publication")
	}
	scopedLoader, ok := idx.graph.(graph_store.ScopedShadowLoadCapable)
	if !ok {
		return fmt.Errorf("backend does not support scoped atomic snapshot publication")
	}
	_, ok = idx.graph.(graph_store.ShadowBatchWriter)
	if !ok {
		return fmt.Errorf("backend does not support rollbackable snapshot batches")
	}
	if _, ok := idx.graph.(graph_store.ScopedShadowBatchWriter); !ok {
		return fmt.Errorf("backend does not support atomic import-binding publication")
	}
	if _, ok := idx.graph.(graph_store.ScopedShadowSidecarWriter); !ok {
		return fmt.Errorf("backend does not support atomic sidecar publication")
	}
	projection, err := repositoryProjection(ctx, stage, idx.workspaceID, idx.repoPrefix)
	if err != nil {
		return fmt.Errorf("build repository projection: %w", err)
	}
	metadataWriter, ok := idx.graph.(graph_store.ScopedShadowMetadataWriter)
	if !ok {
		return fmt.Errorf("backend does not support atomic freshness publication")
	}
	result := shadowSwapResult{
		active:         true,
		shadow:         projection,
		disk:           idx.graph,
		shadowLoader:   loader,
		scopedLoader:   scopedLoader,
		metadataWriter: metadataWriter,
		sidecars:       &sidecars,
	}
	if err := idx.drainShadow(ctx, &result, files); err != nil {
		return err
	}
	return nil
}
