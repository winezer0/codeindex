// Package pipeline orchestrates Phase3 resolver graph-level resolution.
package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/crossrepo"
	"github.com/winezer0/codeindex/resolver/dataflow"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

// WorkspaceMembership maps a repo prefix to its workspace ID.
type WorkspaceMembership func(repoPrefix string) string

// Input represents the context required by the Phase3 resolver.
type Input struct {
	Context                       context.Context
	Graph                         graph_store.ContextGraphWriter
	Resolver                      *resolver.Resolver
	PendingDataflow               PendingDataflowStore
	WorkspaceMembership           WorkspaceMembership
	LSPHelper                     any
	Logger                        *slog.Logger
	DisableStdlibCallableFallback bool
	LocationLimits                dataflow.LocationLimitResolver
	AsyncLimits                   dataflow.AsyncLimitResolver
	Progress                      *indexprogress.Publisher
}

// Result represents the Phase3 resolver execution result.
type Result struct {
	Resolver         *resolver.Resolver
	Resolved         int
	Passes           []PassTiming
	CallFilter       callfilter.Stats
	Resolution       resolver.ResolutionMetrics
	PipelineDuration time.Duration
}

// PassTiming describes one Phase 3 resolver pass duration.
type PassTiming struct {
	Name     string
	Elapsed  time.Duration
	Resolved int
}

// Run executes cross-file graph-level resolution for this repository, excluding external semantic enhancement.
func Run(input Input) (Result, error) {
	if input.Graph == nil {
		return Result{}, nil
	}
	ctx := input.Context
	if ctx == nil {
		return Result{}, graph_store.ErrNilContext
	}
	pipelineStarted := time.Now()
	r := input.Resolver
	if r == nil {
		r = resolver.New(input.Graph)
	} else {
		r.SetGraph(input.Graph)
	}
	if input.WorkspaceMembership != nil {
		r.SetWorkspaceMembership(resolver.WorkspaceMembership(input.WorkspaceMembership))
	}
	if input.LSPHelper != nil {
		r.SetLSPHelper(input.LSPHelper)
	}
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		return Result{Resolver: r}, err
	}
	r.SetCallFilter(filter)
	r.SetStdlibCallableFallbackEnabled(!input.DisableStdlibCallableFallback)
	// Resolver passes mutate shared edge targets and nested node metadata. A
	// MultiIndexer may build several repository Indexers over one graph, so the
	// complete resolution round must be serialized by the backend-owned gate.
	coordinator, ok := input.Graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return Result{Resolver: r}, graph_store.ErrContextReaderUnavailable
	}
	release, err := coordinator.AcquireResolution(ctx)
	if err != nil {
		return Result{Resolver: r}, err
	}
	defer release()
	releaseLexical := r.ReuseLexicalSnapshots()
	defer releaseLexical()
	result := Result{Resolver: r}
	resolutionDuration := time.Duration(0)
	runPass := func(name string, pass func() (int, error)) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		operation := input.Progress.Start(indexprogress.PhaseResolve, name, indexprogress.UnitFacts, 0, 0)
		started := time.Now()
		resolved, err := pass()
		result.CallFilter.Merge(r.TakeCallFilterStats())
		if err != nil {
			operation.Finish(err, resolved)
			return err
		}
		operation.Finish(nil, resolved)
		result.Resolved += resolved
		result.Passes = append(result.Passes, PassTiming{Name: name, Elapsed: time.Since(started), Resolved: resolved})
		return nil
	}
	runResolver := func() (int, error) {
		run, err := r.ResolveAllResult(ctx)
		resolutionDuration += run.Metrics.ResolutionDuration
		result.Resolution = run.Metrics
		return run.Resolved, err
	}
	runPendingDataflow := func() error {
		if input.PendingDataflow == nil || !input.PendingDataflow.HasPending() {
			return nil
		}
		return runPass(indexprogress.OperationResolvePendingDataflow, func() (int, error) {
			return input.PendingDataflow.Process(ctx, 512, r.PendingDataflowBatchProcessor(ctx))
		})
	}
	recordBudget := func(budget *resolver.ValueBindingBudgetError) error {
		return recordValueBindingBudget(ctx, input.Graph, input.Logger, budget)
	}
	passesToRun := []struct {
		name string
		pass func() (int, error)
	}{
		{indexprogress.OperationResolveUnresolved, runResolver},
		{indexprogress.OperationMaterializeParams, func() (int, error) {
			policy := dataflow.MaterializationPolicy{
				LocationLimits: input.LocationLimits,
				AsyncLimits:    input.AsyncLimits,
				RecordBudget:   recordBudget,
			}
			if err := dataflow.MaterializeBindingsWithPolicy(ctx, input.Graph, policy); err != nil {
				return 0, err
			}
			resolved, err := runResolver()
			if err != nil {
				return resolved, err
			}
			return resolved, dataflow.MaterializeExternalCallsWithPolicy(ctx, input.Graph, policy)
		}},
		{indexprogress.OperationInferImplements, func() (int, error) { return r.InferImplements(ctx) }},
		{indexprogress.OperationBindBareNames, func() (int, error) { return r.BindBareNames(ctx) }},
		{indexprogress.OperationRebindReceivers, func() (int, error) { return r.RebindReceivers(ctx) }},
		{indexprogress.OperationSynthesizeCalls, func() (int, error) { return r.SynthesizeExternalCalls(ctx) }},
		{indexprogress.OperationResolvePostExternal, runResolver},
		{indexprogress.OperationRebindReceiverCalls, func() (int, error) { return r.RebindReceiverCalls(ctx) }},
		{indexprogress.OperationNormalizeProvenance, func() (int, error) { return r.NormalizeExternalCallProvenance(ctx) }},
		{indexprogress.OperationResolvePostRebind, runResolver},
		{indexprogress.OperationResolveBuiltins, func() (int, error) {
			resolved, stats, err := passes.ResolveLanguageBuiltinsWithFilter(ctx, r.Graph(), filter)
			result.CallFilter.Merge(stats)
			return resolved, err
		}},
	}
	for _, pass := range passesToRun {
		if err := runPass(pass.name, pass.pass); err != nil {
			return result, err
		}
		if pass.name == indexprogress.OperationResolveUnresolved || pass.name == indexprogress.OperationMaterializeParams ||
			pass.name == indexprogress.OperationResolvePostExternal || pass.name == indexprogress.OperationResolvePostRebind {
			if err := runPendingDataflow(); err != nil {
				return result, err
			}
		}
	}
	cr := crossrepo.NewCrossRepoResolver(r.Graph())
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if input.WorkspaceMembership != nil {
		cr.SetWorkspaceMembership(func(repoPrefix string) string {
			return input.WorkspaceMembership(repoPrefix)
		})
	}
	if err := runPass(indexprogress.OperationResolveCrossRepo, func() (int, error) { return cr.ResolveAll(ctx) }); err != nil {
		return result, err
	}
	if err := runPass(indexprogress.OperationResolveDynamicDispatch, func() (int, error) { return r.ResolveDynamicDispatch(ctx) }); err != nil {
		return result, err
	}
	if err := runPass(indexprogress.OperationGuardCrossPackage, func() (int, error) { return passes.GuardCrossPackageCalls(ctx, r.Graph()) }); err != nil {
		return result, err
	}
	if err := runPendingDataflow(); err != nil {
		return result, err
	}
	// Late receiver and pending-fact resolution can expose parameters after the first binding pass.
	if err := runPass(indexprogress.OperationFinalizeParams, func() (int, error) {
		return 0, dataflow.MaterializeParamsWithPolicy(ctx, input.Graph, dataflow.MaterializationPolicy{
			LocationLimits: input.LocationLimits, AsyncLimits: input.AsyncLimits, RecordBudget: recordBudget,
		})
	}); err != nil {
		return result, err
	}
	if err := normalizeFinalEdgeQuality(ctx, input.Graph); err != nil {
		return result, err
	}
	result.Resolution, err = resolver.MeasureResolutionMetrics(ctx, input.Graph, resolutionDuration)
	if err != nil {
		return result, err
	}
	result.PipelineDuration = time.Since(pipelineStarted)
	if result.CallFilter.FilteredCallsTotal > 0 {
		if input.Logger != nil {
			input.Logger.DebugContext(input.Context, "Filtered low-value calls",
				slog.Int("calls", result.CallFilter.FilteredCallsTotal),
				slog.Int("related_edges", result.CallFilter.FilteredRelatedEdgesTotal),
				slog.Int("cleanup_skipped", result.CallFilter.CleanupSkipped),
			)
		}
	}
	return result, nil
}

// recordValueBindingBudget logs a budget's cause and persists incompleteness on its affected graph nodes.
func recordValueBindingBudget(ctx context.Context, graph graph_store.ContextGraphWriter, logger *slog.Logger, budget *resolver.ValueBindingBudgetError) error {
	if budget == nil {
		return nil
	}
	diagnostic := budget.Diagnostic
	diagnostic.Code = basetypes.GapValueBindingBudget
	if diagnostic.Count <= 0 {
		diagnostic.Count = 1
	}
	detail := fmt.Sprintf("operation=%s, limit=%s", budget.Operation, budget.LimitName)
	if budget.Limit > 0 {
		detail = fmt.Sprintf("%s, observed=%d, limit=%d", detail, budget.Observed, budget.Limit)
	}
	if diagnostic.Message == "" {
		diagnostic.Message = "value-flow work was truncated"
	}
	diagnostic.Message = fmt.Sprintf("%s (%s)", diagnostic.Message, detail)
	if logger != nil {
		logger.WarnContext(ctx, "Resolver value-flow budget exhausted; affected facts are incomplete",
			slog.Any("operation", budget.Operation), slog.String("limit_name", budget.LimitName),
			slog.Int("observed", budget.Observed), slog.Int("limit", budget.Limit), slog.Any("diagnostic", diagnostic))
	}
	seen := map[string]bool{}
	for _, id := range []string{diagnostic.Symbol, diagnostic.NodeID} {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		node, err := graph_store.ReadNodeStrict(ctx, graph, id)
		if err != nil {
			return err
		}
		if node == nil {
			continue
		}
		if err := basetypes.AddValueFlowDiagnostic(node, diagnostic); err != nil {
			return err
		}
		if err := graph.AddNodeContext(ctx, node); err != nil {
			return err
		}
	}
	return nil
}

// normalizeFinalEdgeQuality closes the pipeline after late speculative passes.
// It prevents a stronger Origin from retaining a stale speculative marker and
// keeps explicit resolution state aligned with canonical endpoint identity.
func normalizeFinalEdgeQuality(ctx context.Context, graph graph_store.ContextGraphWriter) error {
	nodes, err := graph_store.ReadAllNodesStrict(ctx, graph)
	if err != nil {
		return err
	}
	nodeByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			nodeByID[node.ID] = node
		}
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		changed := false
		if edge.ResolutionState == basetypes.ResolutionUnresolved && isAuthoritativeResolvedTarget(edge, nodeByID) {
			edge.ResolutionState = basetypes.ResolutionResolved
			if edge.Meta != nil && edge.Meta[basetypes.MetaResolverReason] == basetypes.ResolverReasonUnresolvedTarget {
				delete(edge.Meta, basetypes.MetaResolverReason)
			}
			changed = true
		}
		if edge.ResolutionState == basetypes.ResolutionResolved && basetypes.IsCanonicalUnresolvedTarget(edge.To) {
			edge.ResolutionState = basetypes.ResolutionUnresolved
			changed = true
		}
		if edge.Origin == basetypes.OriginASTInferredFallback && basetypes.IsResolvedTarget(edge.To) {
			edge.Origin = basetypes.OriginASTInferred
			changed = true
		}
		if edge.Origin != basetypes.OriginASTInferredFallback && edge.Origin != basetypes.OriginSpeculative {
			if changed {
				if err := graph.PersistEdgeAttributesContext(ctx, edge); err != nil {
					return err
				}
			}
			continue
		}
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		if _, ok := edge.Meta[basetypes.MetaResolverReason]; !ok {
			reason := basetypes.ResolverReasonUnresolvedTarget
			if edge.Origin == basetypes.OriginSpeculative {
				reason = basetypes.ResolverReasonCrossFileOrDynamic
			}
			edge.Meta[basetypes.MetaResolverReason] = reason
			changed = true
		}
		if changed {
			if err := graph.PersistEdgeAttributesContext(ctx, edge); err != nil {
				return err
			}
		}
	}
	return nil
}

func isAuthoritativeResolvedTarget(edge *basetypes.Edge, nodes map[string]*basetypes.Node) bool {
	if edge == nil || !basetypes.IsResolvedTarget(edge.To) {
		return false
	}
	target := nodes[edge.To]
	if target == nil || basetypes.IsCandidateNode(target) {
		return false
	}
	contract, ok := basetypes.EdgeSemanticContractFor(edge.Kind)
	return !ok || containsNodeKind(contract.To, target.Kind)
}

func containsNodeKind(kinds []basetypes.NodeKind, want basetypes.NodeKind) bool {
	for _, kind := range kinds {
		if kind == want {
			return true
		}
	}
	return false
}

// RunCrossRepoFinalize performs multi-repository global resolution finalization, handling only cross-repo binding and global guards.
func RunCrossRepoFinalize(input Input) (Result, error) {
	if input.Graph == nil {
		return Result{}, nil
	}
	ctx := input.Context
	if ctx == nil {
		return Result{Resolver: input.Resolver}, graph_store.ErrNilContext
	}
	pipelineStarted := time.Now()
	if err := ctx.Err(); err != nil {
		return Result{Resolver: input.Resolver}, err
	}
	coordinator, ok := input.Graph.(graph_store.ContextResolutionCoordinator)
	if !ok {
		return Result{Resolver: input.Resolver}, graph_store.ErrContextReaderUnavailable
	}
	release, err := coordinator.AcquireResolution(ctx)
	if err != nil {
		return Result{Resolver: input.Resolver}, err
	}
	defer release()
	cr := crossrepo.NewCrossRepoResolver(input.Graph)
	if input.WorkspaceMembership != nil {
		cr.SetWorkspaceMembership(func(repoPrefix string) string {
			return input.WorkspaceMembership(repoPrefix)
		})
	}
	if err := ctx.Err(); err != nil {
		return Result{Resolver: input.Resolver}, err
	}
	total, err := cr.ResolveAll(ctx)
	if err != nil {
		return Result{Resolver: input.Resolver, Resolved: total}, err
	}
	guarded, err := passes.GuardCrossPackageCalls(ctx, input.Graph)
	if err != nil {
		return Result{Resolver: input.Resolver, Resolved: total}, err
	}
	total += guarded
	metrics, err := resolver.MeasureResolutionMetrics(ctx, input.Graph, time.Since(pipelineStarted))
	if err != nil {
		return Result{Resolver: input.Resolver, Resolved: total}, err
	}
	return Result{
		Resolver: input.Resolver, Resolved: total, Resolution: metrics,
		PipelineDuration: time.Since(pipelineStarted),
	}, nil
}
