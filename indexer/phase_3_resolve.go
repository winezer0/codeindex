package indexer

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/indexer/internal/importgraph"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/contracts/matching"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
	"github.com/winezer0/parser/modelutils/valueflow"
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
	graph := graphboundary.NewScopedWriter(idx.graph, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID)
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
		AsyncLimits:                   func(_ string) (int, error) { return idx.config.ParserOptions.MaxAsyncBindings, nil },
		LocationLimits: func(_ string) (valueflow.Limits, error) {
			return valueflow.NormalizeLimits(idx.config.ParserOptions.ValueFlowLimits)
		},
		Progress: idx.progress,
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
	semanticOperation := idx.progress.Start(indexprogress.PhaseResolve, indexprogress.OperationSemantic, indexprogress.UnitOperations, 1, 0)
	semanticChanged, err := idx.runSemanticEnrichment(ctx, repo)
	if err != nil {
		semanticOperation.Finish(err, 0)
		return Phase3Report{}, fmt.Errorf("semantic enrichment: %w", err)
	}
	semanticOperation.Finish(nil, 1)
	if semanticChanged && idx.resolver != nil {
		started := time.Now()
		resolveOperation := idx.progress.Start(indexprogress.PhaseResolve, indexprogress.OperationPostSemanticResolve, indexprogress.UnitFacts, 0, 0)
		result, resolveErr := idx.resolver.ResolveAllResult(ctx)
		if resolveErr != nil {
			resolveOperation.Finish(resolveErr, result.Resolved)
			return Phase3Report{}, fmt.Errorf("resolve post-go-analysis graph: %w", resolveErr)
		}
		resolveOperation.Finish(nil, result.Resolved)
		idx.logger.InfoContext(ctx, "indexer phase3 pass completed", slog.String("pass", "resolve_post_go_analysis_graph"), slog.Int64("elapsed_ms", time.Since(started).Milliseconds()), slog.Int("resolved", result.Resolved))
	}
	// Semantic providers can add canonical call edges after the resolver
	// pipeline. Re-run provenance alignment so same-callsite argument edges use
	// the provider's canonical external target as well.
	if idx.resolver != nil {
		normalizeOperation := idx.progress.Start(indexprogress.PhaseResolve, indexprogress.OperationNormalizePostSemantic, indexprogress.UnitFacts, 0, 0)
		if resolved, err := idx.resolver.NormalizeExternalCallProvenance(ctx); err != nil {
			normalizeOperation.Finish(err, resolved)
			return Phase3Report{}, fmt.Errorf("normalize post-semantic call provenance: %w", err)
		} else {
			normalizeOperation.Finish(nil, resolved)
		}
	}
	contractsStarted := time.Now()
	contractOperation := idx.progress.Start(indexprogress.PhaseResolve, indexprogress.OperationContracts, indexprogress.UnitFacts, 0, 0)
	contractResult, err := resolverpipeline.ResolveContracts(resolverpipeline.ContractInput{
		Context:    ctx,
		Graph:      graph,
		RepoPrefix: repo.RepoPrefix,
		RootPath:   repo.RootPath,
	})
	if err != nil {
		contractOperation.Finish(err, 0)
		return Phase3Report{}, err
	}
	contractOperation.Finish(nil, len(contractResult.Matched))
	idx.logger.InfoContext(ctx, "indexer phase3 pass completed", slog.String("pass", "resolve_contracts"), slog.Int64("elapsed_ms", time.Since(contractsStarted).Milliseconds()))
	finalizeOperation := idx.progress.Start(indexprogress.PhaseResolve, indexprogress.OperationFinalizeFlow, indexprogress.UnitFacts, 0, 0)
	unresolvedFacts, unresolvedEvidence, err := idx.finalizePendingDataflow(ctx)
	if err != nil {
		finalizeOperation.Finish(err, 0)
		return Phase3Report{}, fmt.Errorf("finalize pending dataflow: %w", err)
	}
	finalizeOperation.Finish(nil, unresolvedFacts)
	auditOperation := idx.progress.Start(indexprogress.PhaseAudit, indexprogress.OperationAuditGraph, indexprogress.UnitOperations, 1, 0)
	if err := graph_store.AuditGraphContext(ctx, graph); err != nil {
		auditOperation.Finish(err, 0)
		return Phase3Report{}, err
	}
	auditOperation.Finish(nil, 1)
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
	graph := graphboundary.NewScopedWriter(idx.graph, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID)
	beforeRevision, err := graph.ProjectionRevisionContext(ctx)
	if err != nil {
		return false, fmt.Errorf("read pre-semantic graph revision: %w", err)
	}
	semanticStarted := time.Now()
	roots := map[string]string{repo.RepoPrefix: repo.RootPath}
	semanticGraph, err := newSemanticStore(graphboundary.NewScopedWriter(idx.graph, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID))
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
	scopes, err := incrementalScopes(ctx, idx)
	if err != nil {
		return false, fmt.Errorf("collect import binding scopes: %w", err)
	}
	if err := importgraph.PersistImportBindingTargetUnits(ctx, importgraph.TargetUnitOptions{
		Graph: idx.graph, Scopes: scopes, TSAliasCache: idx.prectx.TSAliasCache,
		RepoPrefix: idx.prectx.Repo.RepoPrefix, RootPath: idx.prectx.Repo.RootPath,
		BuildParserContext: idx.buildParserContext,
	}); err != nil {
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
