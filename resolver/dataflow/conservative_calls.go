package dataflow

import (
	"context"
	"errors"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/dataflow/externalflow"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
	"github.com/winezer0/parser/modelutils/valueflow"
)

type conservativeInvocation struct {
	call               *basetypes.Edge
	arguments, results []*basetypes.Edge
}

type conservativeCalls struct {
	graph     graph_store.ContextGraphWriter
	limits    LocationLimitResolver
	used      map[string]int
	seen      map[string]bool
	covered   externalflow.Coverage
	receivers map[conservativeReceiver][]conservativeInvocation
}

type conservativeCallKey struct {
	owner, site, occurrence, file string
	line, column                  int
}

// conservativeKey keeps invocation grouping independent of callee spelling and iteration order.
func conservativeKey(edge *basetypes.Edge) conservativeCallKey {
	fact := basetypes.DataflowFactFromEdge(edge)
	owner := fact.CallerCallable
	if edge.Kind == basetypes.EdgeCalls {
		owner = edge.From
	}
	return conservativeCallKey{owner, fact.CallSiteID, fact.OccurrenceID, edge.SourceFile, edge.Line, edge.SourceCol}
}

// conservativeBindingIndex reads each relation family once instead of rescanning shared callees per call.
func conservativeBindingIndex(ctx context.Context, graph graph_store.ContextGraphWriter, kind basetypes.EdgeKind) (map[conservativeCallKey][]*basetypes.Edge, error) {
	index := map[conservativeCallKey][]*basetypes.Edge{}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, graph, kind)
	if err != nil {
		return nil, err
	}
	for edge := range edges {
		key := conservativeKey(edge)
		if key.owner != "" && key.site != "" && key.column > 0 {
			index[key] = append(index[key], edge)
		}
	}
	return index, nil
}

// materializeConservativeCalls adds bounded same-invocation dependencies only where no local body is available.
func materializeConservativeCalls(ctx context.Context, graph graph_store.ContextGraphWriter, limits LocationLimitResolver) error {
	return MaterializeExternalCallsWithPolicy(ctx, graph, MaterializationPolicy{LocationLimits: limits})
}

// MaterializeExternalCallsWithPolicy evaluates model and opaque effects after call targets stabilize.
func MaterializeExternalCallsWithPolicy(ctx context.Context, graph graph_store.ContextGraphWriter, policy MaterializationPolicy) error {
	if graph == nil {
		return nil
	}
	invocations, err := conservativeInvocations(ctx, graph)
	if err != nil {
		return err
	}
	pass := conservativeCalls{graph: graph, limits: policy.LocationLimits, used: map[string]int{}, seen: map[string]bool{}}
	pass.receivers = indexConservativeReceivers(invocations)
	calls := make([]externalflow.Invocation, 0, len(invocations))
	for _, invocation := range invocations {
		calls = append(calls, externalflow.Invocation{Call: invocation.call, Arguments: invocation.arguments, Results: invocation.results})
	}
	covered, err := externalflow.Materialize(ctx, graph, calls, externalflow.Policy{Limits: policy.LocationLimits, Admit: pass.admit,
		CallbackLimit: func(owner string) (int, error) { return asyncCallerLimit(owner, policy.AsyncLimits) },
		BindCapture: func(ctx context.Context, edge *basetypes.Edge) error {
			return materializeLocalCaptureInvocation(ctx, graph, edge)
		},
		ValuesMatchOwner: func(ctx context.Context, owner string, values []string) (bool, error) {
			return asyncValuesMatchOwner(ctx, graph, owner, values)
		}})
	if err != nil {
		return err
	}
	pass.covered = covered
	if err := pass.removeCoveredOpaqueResults(ctx, invocations); err != nil {
		return err
	}
	for _, invocation := range invocations {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := pass.materialize(ctx, invocation); err != nil {
			return err
		}
	}
	return nil
}

// conservativeInvocations groups actual call-site facts without using shared callable nodes as value identities.
func conservativeInvocations(ctx context.Context, graph graph_store.ContextGraphWriter) ([]conservativeInvocation, error) {
	calls, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCalls)
	if err != nil {
		return nil, err
	}
	var invocations []conservativeInvocation
	for call := range calls {
		owner, err := graph_store.ReadNodeStrict(ctx, graph, call.From)
		if err != nil {
			return nil, err
		}
		if owner == nil || owner.Meta[basetypes.MetaConservativeValueFlow] != true || call.SourceCol <= 0 {
			continue
		}
		target, err := graph_store.ReadNodeStrict(ctx, graph, call.To)
		if err != nil {
			return nil, err
		}
		if conservativeLocalBody(call, owner, target) {
			continue
		}
		invocations = append(invocations, conservativeInvocation{call: call})
	}
	if len(invocations) == 0 {
		return nil, nil
	}
	arguments, err := conservativeBindingIndex(ctx, graph, basetypes.EdgeArgOf)
	if err != nil {
		return nil, err
	}
	returns, err := conservativeBindingIndex(ctx, graph, basetypes.EdgeReturnsTo)
	if err != nil {
		return nil, err
	}
	for i := range invocations {
		call := invocations[i].call
		key := conservativeKey(call)
		invocations[i] = conservativeInvocationFacts(call, arguments[key], returns[key])
	}
	sort.Slice(invocations, func(i, j int) bool {
		return basetypes.StableEdgeSignature(invocations[i].call) < basetypes.StableEdgeSignature(invocations[j].call)
	})
	return invocations, nil
}

// conservativeLocalBody recognizes source-backed closures even when they have no module classification.
func conservativeLocalBody(call *basetypes.Edge, owner, target *basetypes.Node) bool {
	if target == nil || target.Kind == basetypes.KindParam || basetypes.IsExternalEdge(call) {
		return false
	}
	if basetypes.IsLocalModuleClass(target.ModuleClass) {
		return true
	}
	return target.Kind == basetypes.KindClosure && call.ResolutionState == basetypes.ResolutionResolved &&
		target.FilePath != "" && target.StartLine > 0 && target.ScopeID != "" && target.ScopeID == owner.ScopeID
}

// conservativeInvocationFacts selects argument and result edges by exact owner, occurrence and source position.
func conservativeInvocationFacts(call *basetypes.Edge, arguments, returns []*basetypes.Edge) conservativeInvocation {
	result := conservativeInvocation{call: call}
	for _, argument := range arguments {
		if conservativeArgumentTarget(call, argument) && sameCandidateCall(call, argument) {
			result.arguments = append(result.arguments, argument)
		}
	}
	if call.Meta[basetypes.MetaCallContentMode] == basetypes.CallContentModeOutput {
		return result
	}
	for _, edge := range returns {
		if (edge.From == call.From || edge.From == call.To) && sameCandidateCall(call, edge) {
			result.results = append(result.results, edge)
		}
	}
	sort.Slice(result.arguments, func(i, j int) bool {
		return basetypes.StableEdgeSignature(result.arguments[i]) < basetypes.StableEdgeSignature(result.arguments[j])
	})
	sort.Slice(result.results, func(i, j int) bool {
		return basetypes.StableEdgeSignature(result.results[i]) < basetypes.StableEdgeSignature(result.results[j])
	})
	return result
}

// materialize retains every actual result slot as a separate candidate endpoint.
func (pass *conservativeCalls) materialize(ctx context.Context, invocation conservativeInvocation) error {
	for _, result := range invocation.results {
		if pass.covered[basetypes.StableEdgeSignature(result)] || asyncLifecycleOwnsResult(invocation.call, result) {
			continue
		}
		for _, argument := range invocation.arguments {
			if err := pass.add(ctx, invocation.call, argument.From, result); err != nil {
				return err
			}
		}
		for _, receiver := range basetypes.CallReceiverValues(invocation.call.Meta) {
			if err := pass.add(ctx, invocation.call, receiver, result); err != nil {
				return err
			}
		}
		if err := pass.addReceiverHistory(ctx, invocation, result); err != nil {
			return err
		}
	}
	return nil
}

// asyncLifecycleOwnsResult keeps the opaque fallback from overriding an exact
// deferred-callback contract. The lifecycle materializer may intentionally
// leave a result unbound until the same receiver is activated, or record the
// callback identity on a constructor result for later consumption.
func asyncLifecycleOwnsResult(call, result *basetypes.Edge) bool {
	if call != nil {
		_, starts, returnsCallback := asyncDeferredContract(basetypes.ToNodeFromID(call.To))
		if starts || returnsCallback {
			return true
		}
	}
	if result != nil && result.Meta != nil {
		callback, _ := result.Meta[basetypes.MetaAsyncCallbackTarget].(string)
		return callback != ""
	}
	return false
}

// add admits only real values in one complete scope and preserves the opaque operation as a diagnostic.
func (pass *conservativeCalls) add(ctx context.Context, call *basetypes.Edge, source string, result *basetypes.Edge) error {
	if source == "" || source == result.To {
		return nil
	}
	valid, err := asyncValuesMatchOwner(ctx, pass.graph, call.From, []string{source, result.To})
	if err != nil || !valid {
		return err
	}
	meta := graphcopy.CloneMeta(result.Meta)
	if meta == nil {
		meta = map[string]any{}
	}
	meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	meta[basetypes.MetaCandidate] = true
	meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
	// This dependency is not a projected invocation of a selected callback target.
	delete(meta, basetypes.MetaCallableParameterCandidate)
	delete(meta, basetypes.MetaRefContext)
	edge := &basetypes.Edge{From: source, To: result.To, Kind: basetypes.EdgeValueFlow, SourceFile: call.SourceFile,
		Line: call.Line, SourceCol: call.SourceCol, Origin: basetypes.OriginASTInferred, Meta: meta, ResolutionState: basetypes.ResolutionResolved}
	basetypes.ClearCandidateEvidence(edge)
	identity := basetypes.StableEdgeSignature(edge)
	if pass.seen[identity] {
		return nil
	}
	if err := pass.admit(call.From); err != nil {
		return err
	}
	pass.seen[identity] = true
	if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
		return err
	}
	// The original return binding must not provide a verified shortcut around this opaque dependency.
	resultEdge := graphcopy.CloneEdge(result)
	resultEdge.Meta = graphcopy.CloneMeta(result.Meta)
	resultEdge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	resultEdge.Meta[basetypes.MetaCandidate] = true
	resultEdge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
	if err := pass.graph.AddEdgeContext(ctx, resultEdge); err != nil {
		return err
	}
	return pass.diagnostic(ctx, call, result.To)
}

// admit shares the caller's existing state budget across all opaque result pairs.
func (pass *conservativeCalls) admit(owner string) error {
	limits := valueflow.DefaultLimits()
	var err error
	if pass.limits != nil {
		limits, err = pass.limits(owner)
		if err != nil {
			return err
		}
	}
	limits, err = valueflow.NormalizeLimits(limits)
	if err != nil {
		return err
	}
	if pass.used[owner] >= limits.MaxStates {
		return errors.New(basetypes.GapValueBindingBudget)
	}
	pass.used[owner]++
	return nil
}

// diagnostic retains original call uncertainty on both its owner and actual result.
func (pass *conservativeCalls) diagnostic(ctx context.Context, call *basetypes.Edge, result string) error {
	return externalflow.AddOpaqueDiagnostic(ctx, pass.graph, call, result)
}
