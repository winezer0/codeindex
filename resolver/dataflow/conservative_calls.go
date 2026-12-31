package dataflow

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/dataflow/externalflow"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
	"github.com/winezer0/parser/modelutils/valueflow"
)

type conservativeInvocation struct {
	call                *basetypes.Edge
	callee              *basetypes.Node
	arguments, results  []*basetypes.Edge
	callResultBindings  []*basetypes.Edge
	resultTarget        basetypes.ToNode
	allowOpaqueFallback bool
}

type conservativeCalls struct {
	graph        graph_store.ContextGraphWriter
	limits       LocationLimitResolver
	recordBudget func(*resolver.ValueBindingBudgetError) error
	used         map[string]int
	seen         map[string]bool
	covered      externalflow.Coverage
	modeled      map[basetypes.EdgeKey]*basetypes.Edge
	receivers    map[conservativeReceiver][]conservativeInvocation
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
	invocations, execution, err := conservativeInvocations(ctx, graph)
	if err != nil {
		return err
	}
	if err := materializeCallResultBindings(ctx, graph, invocations); err != nil {
		return err
	}
	pass := conservativeCalls{graph: graph, limits: policy.LocationLimits, recordBudget: policy.RecordBudget, used: map[string]int{}, seen: map[string]bool{}}
	pass.receivers = indexConservativeReceivers(invocations)
	calls := make([]externalflow.Invocation, 0, len(invocations))
	for _, invocation := range invocations {
		calls = append(calls, externalflow.Invocation{Call: invocation.call, Callee: invocation.callee, Arguments: invocation.arguments, Results: invocation.results})
	}
	covered, err := externalflow.Materialize(ctx, graph, calls, externalflow.Policy{Limits: policy.LocationLimits,
		Admit: func(owner string) error { return pass.admit(ctx, owner) }, RecordBudget: policy.RecordBudget,
		CallbackLimit: func(owner string) (int, error) { return asyncCallerLimit(owner, policy.AsyncLimits) },
		Execution:     execution,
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
			if isRecordedValueBindingBudget(err) {
				continue
			}
			return err
		}
	}
	for _, invocation := range invocations {
		for _, result := range invocation.results {
			if _, err := externalflow.ConstrainOpaqueReturn(ctx, graph, invocation.call, invocation.callee, result); err != nil {
				return err
			}
		}
	}
	return nil
}

func materializeCallResultBindings(ctx context.Context, graph graph_store.ContextGraphWriter, invocations []conservativeInvocation) error {
	for _, invocation := range invocations {
		for _, binding := range invocation.callResultBindings {
			if binding.ResolutionState == basetypes.ResolutionUnresolved {
				target, err := graph_store.ReadNodeStrict(ctx, graph, binding.From)
				if err != nil {
					return err
				}
				if target == nil {
					owner, err := graph_store.ReadNodeStrict(ctx, graph, invocation.call.From)
					if err != nil {
						return err
					}
					if owner == nil {
						continue
					}
					identity := invocation.resultTarget
					target = &basetypes.Node{ID: binding.From, Name: identity.Name, QualName: identity.QualName,
						Kind: identity.NodeKind, Language: identity.Language, PkgName: identity.PkgName, TypeName: identity.TypeName,
						ScopeID: identity.ScopeID, WorkspaceID: owner.WorkspaceID, RepoPrefix: owner.RepoPrefix,
						ProjectID: owner.ProjectID, UnitID: owner.UnitID, ArgCount: identity.ArgCount, Meta: map[string]any{}}
					if err := graph.AddNodeContext(ctx, target); err != nil {
						return err
					}
				}
			}
			if err := graph.AddEdgeContext(ctx, binding); err != nil {
				return err
			}
		}
	}
	return nil
}

// conservativeInvocations groups actual call-site facts without using shared callable nodes as value identities.
func conservativeInvocations(ctx context.Context, graph graph_store.ContextGraphWriter) ([]conservativeInvocation, *externalflow.ExecutionFacts, error) {
	returns, err := conservativeBindingIndex(ctx, graph, basetypes.EdgeReturnsTo)
	if err != nil {
		return nil, nil, err
	}
	calls, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCalls)
	if err != nil {
		return nil, nil, err
	}
	var invocations []conservativeInvocation
	var callEdges []*basetypes.Edge
	callees := make(map[string]*basetypes.Node)
	for call := range calls {
		callEdges = append(callEdges, call)
		owner, err := graph_store.ReadNodeStrict(ctx, graph, call.From)
		if err != nil {
			return nil, nil, err
		}
		if owner == nil || call.SourceCol <= 0 {
			continue
		}
		allowOpaqueFallback := owner.Meta[basetypes.MetaConservativeValueFlow] == true
		target, known := callees[call.To]
		if !known {
			target, err = graph_store.ReadNodeStrict(ctx, graph, call.To)
			if err != nil {
				return nil, nil, err
			}
			callees[call.To] = target
		}
		resultTarget, resultState := callResultTarget(call, owner)
		callResultBindings := callResultBindingsForInvocation(call, resultTarget, resultState, returns[conservativeKey(call)])
		if !allowOpaqueFallback && len(callResultBindings) == 0 && !externalflow.HasCallContentModel(call, target) {
			continue
		}
		if conservativeLocalBody(call, owner, target) {
			continue
		}
		invocations = append(invocations, conservativeInvocation{call: call, callee: target, callResultBindings: callResultBindings,
			resultTarget: resultTarget, allowOpaqueFallback: allowOpaqueFallback})
	}
	if len(invocations) == 0 {
		return nil, nil, nil
	}
	arguments, err := conservativeBindingIndex(ctx, graph, basetypes.EdgeArgOf)
	if err != nil {
		return nil, nil, err
	}
	argumentEdges := make([]*basetypes.Edge, 0)
	for _, edges := range arguments {
		argumentEdges = append(argumentEdges, edges...)
	}
	for i := range invocations {
		call := invocations[i].call
		key := conservativeKey(call)
		facts := conservativeInvocationFacts(call, arguments[key], returns[key], invocations[i].allowOpaqueFallback)
		facts.callResultBindings = invocations[i].callResultBindings
		facts.resultTarget = invocations[i].resultTarget
		facts.callee = invocations[i].callee
		invocations[i] = facts
	}
	sortConservativeInvocations(invocations)
	captures, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCaptures)
	if err != nil {
		return nil, nil, err
	}
	var captureEdges []*basetypes.Edge
	for edge := range captures {
		captureEdges = append(captureEdges, edge)
	}
	spawns, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeSpawns)
	if err != nil {
		return nil, nil, err
	}
	var spawnEdges []*basetypes.Edge
	for edge := range spawns {
		spawnEdges = append(spawnEdges, edge)
	}
	var returnEdges []*basetypes.Edge
	for _, edges := range returns {
		returnEdges = append(returnEdges, edges...)
	}
	sort.Slice(returnEdges, func(i, j int) bool {
		return basetypes.StableEdgeSignature(returnEdges[i]) < basetypes.StableEdgeSignature(returnEdges[j])
	})
	flows, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeValueFlow)
	if err != nil {
		return nil, nil, err
	}
	var returnAliases []*basetypes.Edge
	for edge := range flows {
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.HasReturnIndex {
			returnAliases = append(returnAliases, edge)
		}
	}
	sort.Slice(returnAliases, func(i, j int) bool {
		return basetypes.StableEdgeSignature(returnAliases[i]) < basetypes.StableEdgeSignature(returnAliases[j])
	})
	return invocations, &externalflow.ExecutionFacts{Calls: callEdges, Arguments: argumentEdges, Captures: captureEdges,
		Spawns: spawnEdges, Returns: returnEdges, ReturnAliases: returnAliases}, nil
}

// sortConservativeInvocations builds each wire-order key once, rather than
// re-encoding both edges on every sort comparison. Equal keys still use the
// original comparison relation and sort algorithm.
func sortConservativeInvocations(invocations []conservativeInvocation) {
	if len(invocations) < 2 {
		return
	}
	type keyedInvocation struct {
		invocation conservativeInvocation
		signature  string
	}
	keyed := make([]keyedInvocation, len(invocations))
	for i, invocation := range invocations {
		keyed[i] = keyedInvocation{invocation: invocation, signature: basetypes.StableEdgeSignature(invocation.call)}
	}
	sort.Slice(keyed, func(i, j int) bool {
		return keyed[i].signature < keyed[j].signature
	})
	for i := range keyed {
		invocations[i] = keyed[i].invocation
	}
}

// callResultBindingsForInvocation binds parser placeholders to resolved or exactly typed external call targets.
func callResultBindingsForInvocation(call *basetypes.Edge, target basetypes.ToNode, resolution basetypes.ResolutionState, returns []*basetypes.Edge) []*basetypes.Edge {
	if target.ID == "" {
		return nil
	}
	var bindings []*basetypes.Edge
	for _, result := range returns {
		binding, ok := resolvedCallResultBinding(call, result, target.ID, resolution)
		if ok {
			bindings = append(bindings, binding)
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		return basetypes.StableEdgeSignature(bindings[i]) < basetypes.StableEdgeSignature(bindings[j])
	})
	return bindings
}

func callResultTarget(call *basetypes.Edge, owner *basetypes.Node) (basetypes.ToNode, basetypes.ResolutionState) {
	if call == nil || call.Kind != basetypes.EdgeCalls || call.To == "" {
		return basetypes.ToNode{}, basetypes.ResolutionUnspecified
	}
	unresolved, virtual := call.UnresolvedTargetInfo()
	if basetypes.IsResolvedEdge(call) && !virtual {
		return basetypes.ToNode{ID: call.To, IsResolved: true}, basetypes.ResolutionResolved
	}
	if owner == nil || owner.ScopeID == "" || !virtual {
		return basetypes.ToNode{}, basetypes.ResolutionUnspecified
	}
	fact := basetypes.DataflowFactFromEdge(call)
	importPath, _ := call.Meta[basetypes.MetaImportPath].(string)
	if unresolved.NodeKind != basetypes.KindMethod || unresolved.SymbolName() == "" || unresolved.Language == "" || unresolved.ArgCount == nil ||
		importPath == "" || fact.ReceiverType == "" || fact.ReceiverEvidence != basetypes.ReceiverEvidenceTyped ||
		call.Meta[basetypes.MetaCallee] != unresolved.SymbolName() ||
		(unresolved.PkgName != "" && unresolved.PkgName != importPath) ||
		(unresolved.TypeName != "" && unresolved.TypeName != fact.ReceiverType) ||
		(unresolved.ScopeID != "" && unresolved.ScopeID != owner.ScopeID) {
		return basetypes.ToNode{}, basetypes.ResolutionUnspecified
	}
	canonical := unresolved
	canonical.ID = ""
	canonical.IsResolved = true
	canonical.Name = unresolved.SymbolName()
	canonical.Method = ""
	canonical.FilePath = ""
	canonical.StartLine = 0
	canonical.StartCol = 0
	canonical.PkgName = importPath
	canonical.TypeName = fact.ReceiverType
	canonical.ScopeID = owner.ScopeID
	canonical.QualName = importPath + "." + fact.ReceiverType + "." + unresolved.SymbolName()
	canonical.ID = canonical.NativeNodeID()
	return canonical, basetypes.ResolutionUnresolved
}

// resolvedCallResultBinding converts one opaque parser placeholder into a call-result binding.
// Parser adapters may anchor the placeholder at its caller or candidate callee;
// exact callsite ownership and callee metadata must still agree.
func resolvedCallResultBinding(call, result *basetypes.Edge, target string, resolution basetypes.ResolutionState) (*basetypes.Edge, bool) {
	if call == nil || result == nil {
		return nil, false
	}
	callee, _ := result.Meta[basetypes.MetaCalleeTarget].(string)
	if call.Kind != basetypes.EdgeCalls || result.Kind != basetypes.EdgeReturnsTo ||
		callee == "" || (result.From != call.From && result.From != callee) || target == "" || !sameCandidateCall(call, result) ||
		result.Meta[basetypes.MetaReturnsToCall] != true {
		return nil, false
	}
	fact := basetypes.DataflowFactFromEdge(result)
	assumption, _ := result.Meta[basetypes.MetaValueAssumption].(string)
	proof, _ := result.Meta[basetypes.MetaValueProof].(string)
	candidate, _ := result.Meta[basetypes.MetaCandidate].(bool)
	if !fact.HasReturnIndex || !candidate || proof != basetypes.ValueProofCandidate || assumption != basetypes.ValueAssumptionOpaqueCall {
		return nil, false
	}
	if resolution == basetypes.ResolutionResolved {
		if !basetypes.IsResolvedEdge(call) || call.HasUnresolvedTarget() || target != call.To ||
			!exactCallResultTargetMatches(callee, call.To) {
			return nil, false
		}
	} else if resolution != basetypes.ResolutionUnresolved || basetypes.IsResolvedEdge(call) ||
		!call.HasUnresolvedTarget() || (callee != call.To && !compatibleUnresolvedCallTargets(callee, call.To)) {
		return nil, false
	}
	binding := graphcopy.CloneEdge(result)
	binding.SetSourceID(target)
	binding.Meta = graphcopy.CloneMeta(result.Meta)
	if resolution == basetypes.ResolutionResolved {
		binding.Meta[basetypes.MetaCalleeTarget] = target
	} else {
		binding.Meta[basetypes.MetaCalleeTarget] = callee
	}
	delete(binding.Meta, basetypes.MetaCandidate)
	delete(binding.Meta, basetypes.MetaValueProof)
	delete(binding.Meta, basetypes.MetaValueAssumption)
	basetypes.ClearCandidateEvidence(binding)
	binding.ResolutionState = resolution
	return binding, true
}

// exactCallResultTargetMatches permits explicit wildcard placeholders only after
// the caller, callsite and AST occurrence have already matched exactly.
func exactCallResultTargetMatches(unresolvedID, resolvedID string) bool {
	if unresolvedID != "" && unresolvedID == resolvedID {
		return true
	}
	if basetypes.UnresolvedCallTargetMatches(unresolvedID, resolvedID) {
		return true
	}
	if !basetypes.IsUnresolvedTarget(unresolvedID) || basetypes.IsUnresolvedTarget(resolvedID) {
		return false
	}
	unresolved, resolved := basetypes.ToNodeFromID(unresolvedID), basetypes.ToNodeFromID(resolvedID)
	if unresolved.NodeKind == "" || unresolved.NodeKind != resolved.NodeKind || unresolved.SymbolName() == "" || unresolved.SymbolName() != resolved.SymbolName() {
		return false
	}
	for _, fields := range [][2]string{
		{unresolved.PkgName, resolved.PkgName}, {unresolved.Language, resolved.Language},
		{unresolved.TypeName, resolved.TypeName}, {unresolved.ScopeID, resolved.ScopeID},
		{unresolved.QualName, resolved.QualName}, {unresolved.FilePath, resolved.FilePath},
	} {
		if fields[0] != "" && fields[0] != "*" && fields[1] != "" && fields[0] != fields[1] {
			return false
		}
	}
	return true
}

func compatibleUnresolvedCallTargets(first, second string) bool {
	if !basetypes.IsUnresolvedTarget(first) || !basetypes.IsUnresolvedTarget(second) {
		return false
	}
	a, b := basetypes.ToNodeFromID(first), basetypes.ToNodeFromID(second)
	if a.NodeKind == "" || a.NodeKind != b.NodeKind || a.SymbolName() == "" || a.SymbolName() != b.SymbolName() {
		return false
	}
	for _, fields := range [][2]string{
		{a.PkgName, b.PkgName}, {a.Language, b.Language}, {a.TypeName, b.TypeName}, {a.ScopeID, b.ScopeID},
		{a.QualName, b.QualName}, {a.FilePath, b.FilePath},
	} {
		if fields[0] != "" && fields[1] != "" && fields[0] != fields[1] {
			return false
		}
	}
	if a.ArgCount != nil && b.ArgCount != nil && a.ArgCount.String() != b.ArgCount.String() {
		return false
	}
	return (a.StartLine == 0 || b.StartLine == 0 || a.StartLine == b.StartLine) &&
		(a.StartCol == 0 || b.StartCol == 0 || a.StartCol == b.StartCol)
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
func conservativeInvocationFacts(call *basetypes.Edge, arguments, returns []*basetypes.Edge, allowOpaqueFallback bool) conservativeInvocation {
	result := conservativeInvocation{call: call, allowOpaqueFallback: allowOpaqueFallback}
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
	if !invocation.allowOpaqueFallback {
		return nil
	}
	for _, result := range invocation.results {
		if pass.covered[basetypes.StableEdgeSignature(result)] || asyncLifecycleOwnsResult(conservativeCallIdentity(invocation), result) ||
			analysiscontract.IsRequestSourceReturn(result) {
			continue
		}
		for _, argument := range invocation.arguments {
			if !externalflow.OpaqueArgumentMayFlowToReturn(invocation.call, invocation.callee, argument, result) {
				continue
			}
			if err := pass.add(ctx, invocation.call, argument.From, result); err != nil {
				return err
			}
		}
		for _, receiver := range basetypes.CallReceiverContentValues(invocation.call.Meta) {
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

func conservativeCallIdentity(invocation conservativeInvocation) basetypes.ToNode {
	if invocation.callee != nil {
		return invocation.callee.IdentityTarget()
	}
	return invocation.call.TargetIdentity()
}

// asyncLifecycleOwnsResult keeps the opaque fallback from overriding an exact
// deferred-callback contract. The lifecycle materializer may intentionally
// leave a result unbound until the same receiver is activated, or record the
// callback identity on a constructor result for later consumption.
func asyncLifecycleOwnsResult(target basetypes.ToNode, result *basetypes.Edge) bool {
	_, starts, returnsCallback := asyncDeferredContract(target)
	if starts || returnsCallback {
		return true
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
	pass.retainModeledDependency(edge)
	basetypes.ClearCandidateEvidence(edge)
	identity := basetypes.StableEdgeSignature(edge)
	if pass.seen[identity] {
		return nil
	}
	if err := pass.admit(ctx, call.From); err != nil {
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
func (pass *conservativeCalls) admit(ctx context.Context, owner string) error {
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
		diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueBindingBudget, Symbol: owner, NodeID: owner,
			Message: "conservative external-call flow exceeded the caller value-flow state bound", Count: 1}
		if node, readErr := graph_store.ReadNodeStrict(ctx, pass.graph, owner); readErr != nil {
			return readErr
		} else if node != nil {
			diagnostic.FilePath, diagnostic.Line, diagnostic.Column = node.FilePath, node.StartLine, node.StartCol
		}
		budget := &resolver.ValueBindingBudgetError{Operation: "conservative_external_call_flow", Diagnostic: diagnostic,
			LimitName: "local_value_flow_state", Observed: pass.used[owner] + 1, Limit: limits.MaxStates}
		if pass.recordBudget == nil {
			return budget
		}
		if err := pass.recordBudget(budget); err != nil {
			return err
		}
		budget.Recorded = true
		return budget
	}
	pass.used[owner]++
	return nil
}

// diagnostic retains original call uncertainty on both its owner and actual result.
func (pass *conservativeCalls) diagnostic(ctx context.Context, call *basetypes.Edge, result string) error {
	return externalflow.AddOpaqueDiagnostic(ctx, pass.graph, call, result)
}
