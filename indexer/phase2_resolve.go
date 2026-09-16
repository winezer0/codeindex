package indexer

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/winezer0/codeindex/enrich"
	moduleenrich "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/contracts/matching"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// Phase3Report summarizes resolver and contract work completed for one graph.
type Phase3Report struct {
	ResolverPassCount          int
	ResolverRun                resolver.ResolutionMetrics
	ResolverPipelineDuration   time.Duration
	ContractMatchCount         int
	ContractCrossRepoMatches   int
	UnresolvedDataflowFacts    int
	UnresolvedDataflowEvidence []PendingDataflowEvidence
}

func (idx *Indexer) shouldRunSemanticEnrichment() bool {
	return idx.semanticMgr != nil && idx.config.EnableSemanticPhase
}

// Phase2EnrichGraph performs deterministic graph enhancement without resolving UNRS semantic placeholders.
func (idx *Indexer) Phase2EnrichGraph(ctx context.Context) error {
	if idx == nil || idx.graph == nil {
		return nil
	}
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	coordinator, ok := idx.graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return nil
	}
	release, err := coordinator.AcquireResolution(ctx)
	if err != nil {
		return fmt.Errorf("acquire enrichment lock: %w", err)
	}
	defer release()
	graph := idx.scopedGraph()
	manifestSpecs := make([]moduleenrich.ManifestSpecGroup, 0)
	if idx.prectx.ModuleIndex != nil {
		for _, module := range idx.prectx.ModuleIndex.ModulesForProject(".") {
			manifestSpecs = append(manifestSpecs, moduleenrich.ManifestSpecGroup{
				FilePath: module.ManifestPath,
				Specs:    module.Dependencies,
			})
		}
	}
	if _, err := enrich.Run(enrich.Input{
		Context:       ctx,
		Graph:         graph,
		ManifestSpecs: manifestSpecs,
		Workspace:     idx.prectx.Workspace,
		Members:       idx.prectx.Members,
		PackageIndex:  idx.prectx.PackageIndex,
		TSAliasCache:  idx.prectx.TSAliasCache,
		RepoPrefix:    idx.prectx.Repo.RepoPrefix,
		RootPath:      idx.prectx.Repo.RootPath,
		Logger:        idx.logger,
	}); err != nil {
		return fmt.Errorf("graph enrichment: %w", err)
	}
	if err := idx.persistImportBindingTargetUnits(ctx); err != nil {
		return fmt.Errorf("persist import binding target units: %w", err)
	}
	if err := idx.projectModuleBindingDependencies(ctx, graph, manifestSpecs); err != nil {
		return fmt.Errorf("project module binding dependencies: %w", err)
	}
	return nil
}

func (idx *Indexer) projectModuleBindingDependencies(ctx context.Context, writer graph_store.MutationWriter, groups []moduleenrich.ManifestSpecGroup) error {
	scopes, err := incrementalScopes(ctx, idx)
	if err != nil {
		return err
	}
	specs := make([]manifest.Spec, 0)
	for _, group := range groups {
		specs = append(specs, group.Specs...)
	}
	ownModulePath := ""
	if idx.prectx.PackageIndex != nil {
		ownModulePath = idx.prectx.PackageIndex.ModulePath()
	}
	var desired, current []*basetypes.Edge
	read := func(snapshot graph_store.ContextReader) error {
		bindingReader, ok := snapshot.(graph_store.ScopedImportBindingSnapshotReader)
		if !ok {
			return graph_store.ErrContextReaderUnavailable
		}
		dependencyReader, ok := snapshot.(moduleenrich.BindingDependencyReader)
		if !ok {
			return graph_store.ErrContextReaderUnavailable
		}
		edgeReader, ok := snapshot.(graph_store.ContextEdgeQueryReader)
		if !ok {
			return graph_store.ErrContextReaderUnavailable
		}
		bindings := make([]graph_store.ImportBinding, 0)
		for _, codeScope := range scopes {
			items, readErr := bindingReader.ListAllImportBindingsInScopeContext(ctx, codeScope)
			if readErr != nil {
				return readErr
			}
			bindings = append(bindings, items...)
			edges, readErr := edgeReader.QueryEdgesContext(ctx, graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeDependsOnModule}, WorkspaceIDs: []string{codeScope.WorkspaceID}, RepoPrefixes: []string{codeScope.RepoPrefix}, ProjectIDs: []string{codeScope.ProjectID}, ScopeIDs: []string{codeScope.ScopeID}})
			if readErr != nil {
				return readErr
			}
			current = append(current, edges...)
		}
		var buildErr error
		desired, buildErr = moduleenrich.BuildBindingDependencies(moduleenrich.BindingDependencyInput{Context: ctx, Graph: dependencyReader, Bindings: bindings, Specs: specs, OwnModulePath: ownModulePath})
		return buildErr
	}
	if provider, ok := idx.graph.(graph_store.ContextReadSessionProvider); ok {
		err = provider.WithContextReadSession(ctx, read)
	} else {
		err = read(idx.graph)
	}
	if err != nil {
		return err
	}
	_, err = moduleenrich.ReconcileBindingDependencies(ctx, writer, current, desired)
	return err
}

// Phase3ResolveGraph performs cross-file graph-level resolution and resolver semantic enhancement.
func (idx *Indexer) Phase3ResolveGraph(ctx context.Context) error {
	_, err := idx.Phase3ResolveGraphReport(ctx)
	return err
}

// Phase3ResolveGraphReport performs resolver and contract passes and returns their summary.
func (idx *Indexer) Phase3ResolveGraphReport(ctx context.Context) (Phase3Report, error) {
	if idx == nil || idx.graph == nil {
		return Phase3Report{}, nil
	}
	if ctx == nil {
		return Phase3Report{}, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return Phase3Report{}, err
	}
	var lspHelper any
	repo := idx.prectx.Repo
	graph := idx.scopedGraph()
	if idx.config.EnableLSP && idx.semanticMgr != nil {
		lspHelper = idx.semanticMgr.BuildLSPHelper(repo.RootPath, repo.RepoPrefix)
	}
	res, err := resolverpipeline.Run(resolverpipeline.Input{
		Context:                       ctx,
		Graph:                         graph,
		Resolver:                      idx.resolver,
		PendingDataflow:               idx.pendingDataflowStore,
		WorkspaceMembership:           idx.workspaceFn,
		LSPHelper:                     lspHelper,
		Logger:                        idx.logger,
		DisableStdlibCallableFallback: !idx.config.EnableStdlibCallableFallback,
	})
	if err != nil {
		return Phase3Report{}, err
	}
	idx.resolver = res.Resolver
	for _, pass := range res.Passes {
		idx.logger.InfoContext(ctx, "indexer phase3 pass completed", slog.String("pass", pass.Name), slog.Int64("elapsed_ms", pass.Elapsed.Milliseconds()), slog.Int("resolved", pass.Resolved))
	}
	preSemanticEdges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return Phase3Report{}, fmt.Errorf("read pre-semantic edges: %w", err)
	}
	demand := resolutionmetrics.SummarizeUnresolvedDiagnostics(preSemanticEdges)
	idx.logger.InfoContext(ctx, "semantic demand classified", slog.Int("unresolved", demand.Total), slog.Int("provider_edges", demand.NeedsProvider), slog.Int("provider_files", len(demand.ProviderFiles)), slog.Any("reasons", demand.ByReason))
	semanticChanged, err := idx.runSemanticEnrichment(ctx, repo)
	if err != nil {
		return Phase3Report{}, fmt.Errorf("semantic enrichment: %w", err)
	}
	if semanticChanged && idx.resolver != nil {
		started := time.Now()
		result, resolveErr := idx.resolver.ResolveAllResult(ctx)
		if resolveErr != nil {
			return Phase3Report{}, fmt.Errorf("resolve post-go-analysis graph: %w", resolveErr)
		}
		idx.logger.InfoContext(ctx, "indexer phase3 pass completed", slog.String("pass", "resolve_post_go_analysis_graph"), slog.Int64("elapsed_ms", time.Since(started).Milliseconds()), slog.Int("resolved", result.Resolved))
	}
	// Semantic providers can add canonical call edges after the resolver
	// pipeline. Re-run provenance alignment so same-callsite argument edges use
	// the provider's canonical external target as well.
	if idx.resolver != nil {
		if _, err := idx.resolver.NormalizeExternalCallProvenance(ctx); err != nil {
			return Phase3Report{}, fmt.Errorf("normalize post-semantic call provenance: %w", err)
		}
	}
	contractsStarted := time.Now()
	contractResult, err := resolverpipeline.ResolveContracts(resolverpipeline.ContractInput{
		Context:    ctx,
		Graph:      graph,
		RepoPrefix: repo.RepoPrefix,
		RootPath:   repo.RootPath,
	})
	if err != nil {
		return Phase3Report{}, err
	}
	idx.logger.InfoContext(ctx, "indexer phase3 pass completed", slog.String("pass", "resolve_contracts"), slog.Int64("elapsed_ms", time.Since(contractsStarted).Milliseconds()))
	unresolvedFacts, unresolvedEvidence, err := idx.finalizePendingDataflow(ctx)
	if err != nil {
		return Phase3Report{}, fmt.Errorf("finalize pending dataflow: %w", err)
	}
	if err := graph_store.AuditGraphContext(ctx, graph); err != nil {
		return Phase3Report{}, err
	}
	return Phase3Report{
		ResolverPassCount:          len(res.Passes),
		ResolverRun:                res.Resolution,
		ResolverPipelineDuration:   res.PipelineDuration,
		ContractMatchCount:         len(contractResult.Matched),
		ContractCrossRepoMatches:   countCrossRepoContracts(contractResult),
		UnresolvedDataflowFacts:    unresolvedFacts,
		UnresolvedDataflowEvidence: unresolvedEvidence,
	}, nil
}

const maxUnresolvedDataflowEvidence = 64

// finalizePendingDataflow consumes facts whose source still has no canonical node.
// Such facts cannot become valid graph edges because UNRS::From is forbidden at the
// persistence boundary; a bounded sample is retained in the operation result instead.
func (idx *Indexer) finalizePendingDataflow(ctx context.Context) (int, []PendingDataflowEvidence, error) {
	if idx == nil {
		return 0, nil, nil
	}
	return finalizePendingDataflowStore(ctx, idx.pendingDataflowStore)
}
func finalizePendingDataflowStore(ctx context.Context, store resolverpipeline.PendingDataflowStore) (int, []PendingDataflowEvidence, error) {
	if store == nil || !store.HasPending() {
		return 0, nil, nil
	}
	evidence := make([]PendingDataflowEvidence, 0, maxUnresolvedDataflowEvidence)
	count, err := store.Process(ctx, 512, func(facts []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		for _, fact := range facts {
			if len(evidence) >= maxUnresolvedDataflowEvidence {
				break
			}
			reason := "invalid_dataflow_endpoint_after_resolution"
			pending := fact.ToEdge(fact.SourceKey)
			if pending != nil && basetypes.IsCanonicalUnresolvedTarget(pending.From) {
				reason = "source_unresolved_after_resolution"
			} else if pending != nil && basetypes.IsCanonicalUnresolvedTarget(pending.To) {
				reason = "target_unresolved_after_resolution"
			}
			evidence = append(evidence, PendingDataflowEvidence{
				Kind: fact.Kind, SourceKey: fact.SourceKey, TargetID: fact.TargetID,
				SourceFile: fact.SourceFile, Line: fact.Line,
				Reason: reason,
			})
		}
		return nil, len(facts), nil
	})
	return count, evidence, err
}

// runSemanticEnrichment applies optional compiler-grade enrichment for one repository.
func (idx *Indexer) runSemanticEnrichment(ctx context.Context, repo precontext.RepoContext) (bool, error) {
	if !idx.shouldRunSemanticEnrichment() {
		return false, nil
	}
	graph := idx.scopedGraph()
	beforeRevision, err := graph.ProjectionRevisionContext(ctx)
	if err != nil {
		return false, fmt.Errorf("read pre-semantic graph revision: %w", err)
	}
	semanticStarted := time.Now()
	roots := map[string]string{repo.RepoPrefix: repo.RootPath}
	semanticGraph, err := newSemanticStore(idx.scopedGraph())
	if err != nil {
		return false, fmt.Errorf("semantic store unavailable: %w", err)
	}
	results, err := idx.semanticMgr.EnrichAll(ctx, semanticGraph, roots)
	if err != nil {
		return false, fmt.Errorf("run semantic providers: %w", err)
	}
	if len(results) > 0 {
		idx.logger.InfoContext(ctx, "semantic enrichment completed", slog.Int("providers", len(results)), slog.Int64("elapsed_ms", time.Since(semanticStarted).Milliseconds()))
	}
	importBindingStarted := time.Now()
	if err := idx.persistGoPackageImportBindings(ctx); err != nil {
		return false, fmt.Errorf("persist Go import bindings: %w", err)
	} else {
		idx.logger.InfoContext(ctx, "indexer phase3 pass completed", slog.String("pass", "persist_go_import_bindings"), slog.Int64("elapsed_ms", time.Since(importBindingStarted).Milliseconds()))
	}
	if err := idx.persistImportBindingTargetUnits(ctx); err != nil {
		return false, fmt.Errorf("persist import binding target units: %w", err)
	}
	afterRevision, err := graph.ProjectionRevisionContext(ctx)
	if err != nil {
		return false, fmt.Errorf("read post-semantic graph revision: %w", err)
	}
	return beforeRevision != afterRevision, nil
}

// countCrossRepoContracts counts matches crossing repository boundaries.
func countCrossRepoContracts(result matching.MatchResult) int {
	count := 0
	for _, link := range result.Matched {
		if link.CrossRepo {
			count++
		}
	}
	return count
}
func (idx *Indexer) persistGoPackageImportBindings(ctx context.Context) error {
	writer, ok := idx.graph.(graph_store.ScopedImportBindingWriter)
	if !ok || idx.semanticMgr == nil || idx.prectx == nil {
		return nil
	}
	provider := idx.semanticMgr.GoAnalysisProvider()
	if provider == nil {
		return nil
	}
	bindings := provider.ImportBindings(idx.prectx.Repo.RootPath)
	sort.SliceStable(bindings, func(i, j int) bool {
		left, right := bindings[i], bindings[j]
		if left.FilePath != right.FilePath {
			return left.FilePath < right.FilePath
		}
		if left.StartLine != right.StartLine {
			return left.StartLine < right.StartLine
		}
		if left.StartCol != right.StartCol {
			return left.StartCol < right.StartCol
		}
		if left.LocalName != right.LocalName {
			return left.LocalName < right.LocalName
		}
		return left.ImportPath < right.ImportPath
	})
	stored := make([]graph_store.ImportBinding, 0, len(bindings))
	ordinals := make(map[string]int)
	for _, binding := range bindings {
		if idx.importNames.Has(basetypes.LanguageGo, binding.ImportPath) {
			continue
		}
		projectID := idx.projectIDForRelPathLanguage(binding.FilePath, basetypes.LanguageGo)
		scopeID, err := idx.scopeIDForProject(projectID)
		if err != nil {
			return fmt.Errorf("build Go import binding scope: %w", err)
		}
		location := fmt.Sprintf("%s:%d:%d", binding.FilePath, binding.StartLine, binding.StartCol)
		ordinal := ordinals[location]
		ordinals[location] = ordinal + 1
		importedName := binding.DeclaredPackageName
		if importedName == "" {
			importedName = binding.LocalName
		}
		hint := langimports.ImportCodeUnitHint(basetypes.LanguageGo, binding.ImportPath, "", basetypes.ImportBindingKindPackage)
		parserContext, contextErr := idx.buildParserContext(binding.FilePath, basetypes.LanguageGo)
		if contextErr != nil {
			return fmt.Errorf("build Go import binding context: %w", contextErr)
		}
		hint.ModuleID = parserContext.ImportModuleID(binding.ImportPath)
		classification := basetypes.ImportTargetClassification(langimports.ClassifyImportModule(parserContext, basetypes.LanguageGo, binding.ImportPath))
		stored = append(stored, graph_store.ImportBinding{WorkspaceID: idx.prectx.Repo.WorkspaceID, ScopeID: scopeID, RepoPrefix: idx.prectx.Repo.RepoPrefix, ProjectID: projectID, FilePath: binding.FilePath, Language: basetypes.LanguageGo, ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceGoPackages, binding.FilePath, binding.StartLine, binding.StartCol), RawImportPath: binding.ImportPath, ImportPath: binding.ImportPath, LocalName: binding.LocalName, ImportedName: "", DeclaredPackageName: importedName, UnitHint: hint, StartLine: binding.StartLine, StartCol: binding.StartCol, BindingOrdinal: ordinal, BindingKind: basetypes.ImportBindingKindPackage, ResolutionSource: basetypes.ImportBindingSourceGoPackages, Origin: basetypes.OriginASTResolved, ModuleClass: classification.ModuleClass, ResolutionState: classification.State})
	}
	return writer.UpsertImportBindingsInScopeContext(ctx, stored)
}
