// Package externalflow materializes finite external content effects over actual invocation facts.
package externalflow

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// Invocation contains only facts already matched to one actual source invocation.
type Invocation struct {
	Call               *basetypes.Edge
	Callee             *basetypes.Node
	Arguments, Results []*basetypes.Edge
}

// calleeIdentity uses the exact graph declaration or the facts attached to the call.
func (invocation Invocation) calleeIdentity() basetypes.ToNode {
	if invocation.Call == nil {
		return basetypes.ToNode{}
	}
	if node := invocation.Callee; node != nil && node.ID == invocation.Call.To && !invocation.Call.HasUnresolvedTarget() {
		return node.IdentityTarget()
	}
	return invocation.Call.TargetIdentity()
}

// SameInvocation shares exact binding matching with the parent materializer.
// Missing occurrence IDs remain compatible; evidence promotion requires them separately.
func SameInvocation(call, edge *basetypes.Edge) bool {
	if call == nil || edge == nil {
		return false
	}
	caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	callSite, _ := call.Meta[basetypes.MetaCallSiteID].(string)
	edgeSite, _ := edge.Meta[basetypes.MetaCallSiteID].(string)
	return caller == call.From && callSite != "" && callSite == edgeSite &&
		call.SourceCol > 0 && call.SourceFile == edge.SourceFile && call.Line == edge.Line && call.SourceCol == edge.SourceCol &&
		call.Meta[basetypes.MetaOccurrenceID] == edge.Meta[basetypes.MetaOccurrenceID]
}

// bindingConflicts excludes known contradictions without treating missing identity as conflict.
func bindingConflicts(call, edge *basetypes.Edge) bool {
	if call == nil || edge == nil {
		return true
	}
	fact, owner := basetypes.DataflowFactFromEdge(edge), basetypes.DataflowFactFromEdge(call)
	if owner.CallerCallable != "" && owner.CallerCallable != call.From ||
		fact.CallerCallable != "" && fact.CallerCallable != call.From ||
		fact.CallSiteID != "" && owner.CallSiteID != "" && fact.CallSiteID != owner.CallSiteID ||
		fact.OccurrenceID != "" && owner.OccurrenceID != "" && fact.OccurrenceID != owner.OccurrenceID ||
		edge.SourceFile != "" && call.SourceFile != "" && edge.SourceFile != call.SourceFile ||
		edge.Line > 0 && call.Line > 0 && edge.Line != call.Line ||
		edge.SourceCol > 0 && call.SourceCol > 0 && edge.SourceCol != call.SourceCol {
		return true
	}
	if fact.CalleeTarget != "" && fact.CalleeTarget != call.To && !basetypes.IsUnresolvedTarget(fact.CalleeTarget) {
		return true
	}
	switch edge.Kind {
	case basetypes.EdgeReturnsTo:
		return fact.HasReturnIndex && fact.ReturnIndex < 0 || edge.From != "" && edge.From != call.To && edge.From != call.From
	case basetypes.EdgeArgOf:
		return edge.To != "" && edge.To != call.To && !edge.HasUnresolvedTarget() ||
			fact.HasArgIndex && (fact.ArgIndex <= 0 || call.ArgCount != nil && call.ArgCount.IsExact() && fact.ArgIndex > call.ArgCount.Min)
	default:
		return false
	}
}

// compatibleInvocation prevents contradictory bindings from producing or discharging model proof.
func compatibleInvocation(invocation Invocation) Invocation {
	filter := func(edges []*basetypes.Edge) []*basetypes.Edge {
		var kept []*basetypes.Edge
		for _, edge := range edges {
			if !bindingConflicts(invocation.Call, edge) {
				kept = append(kept, edge)
			}
		}
		return kept
	}
	invocation.Arguments, invocation.Results = filter(invocation.Arguments), filter(invocation.Results)
	return invocation
}

// Policy supplies existing caller budgets and complete-scope validation without importing the parent package.
type Policy struct {
	Limits           func(string) (valueflow.Limits, error)
	ValuesMatchOwner func(context.Context, string, []string) (bool, error)
	Admit            func(string) error
	RecordBudget     func(*resolver.ValueBindingBudgetError) error
	CallbackLimit    func(string) (int, error)
	BindCapture      func(context.Context, *basetypes.Edge) error
	Execution        *ExecutionFacts
}

// ExecutionFacts retains actual calls and their caller-owned bindings for interprocedural state dependencies.
type ExecutionFacts struct {
	Calls, Arguments, Captures, Spawns []*basetypes.Edge
	Returns, ReturnAliases             []*basetypes.Edge
}

// Coverage records precisely which actual return facts have complete content dependencies.
type Coverage map[string]bool

type materializer struct {
	graph               graph_store.ContextGraphWriter
	policy              Policy
	activeCall          *basetypes.Edge
	used                map[string]int
	fields              map[string][]*basetypes.Edge
	files               map[string][]*basetypes.Node
	outputs             map[outputSite][]*basetypes.Node
	callbacks           map[string]int
	stateOrigins        map[string][]Invocation
	stateReceivers      map[string][]Invocation
	stateSites          map[outputSite]Invocation
	stateDependencies   map[string]map[string]bool
	receiverBindings    map[string]*receiverBindingIndex
	stateInvocations    []Invocation
	stateReceiverOwners map[string][]Invocation
	receiverExecution   *receiverExecutionIndex
	callees             map[string]*basetypes.Node
}

// Materialize applies exact catalog models; unmatched or unsupported operations remain eligible for conservative fallback.
func Materialize(ctx context.Context, graph graph_store.ContextGraphWriter, calls []Invocation, policy Policy) (Coverage, error) {
	covered := Coverage{}
	pass := materializer{graph: graph, policy: policy, used: map[string]int{}, files: map[string][]*basetypes.Node{}, callbacks: map[string]int{}}
	calls, err := pass.bindCallees(ctx, calls)
	if err != nil {
		return nil, err
	}
	pass.indexReceiverState(calls)
	if err := pass.opaqueOutputCalls(ctx); err != nil {
		return nil, err
	}
	if err := pass.opaqueCallbacks(ctx, calls); err != nil {
		return nil, err
	}
	for _, invocation := range calls {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pass.activeCall = invocation.Call
		if err := pass.materializeInvocation(ctx, compatibleInvocation(invocation), covered); err != nil {
			if isRecordedBudget(err) {
				continue
			}
			return nil, err
		}
	}
	return covered, nil
}

// bindCallees reuses already loaded declarations and resolves the remaining native IDs in one batch.
func (pass *materializer) bindCallees(ctx context.Context, calls []Invocation) ([]Invocation, error) {
	if pass.callees == nil {
		pass.callees = make(map[string]*basetypes.Node)
	}
	for _, invocation := range calls {
		if node := invocation.Callee; node != nil && invocation.Call != nil && node.ID == invocation.Call.To {
			pass.callees[node.ID] = node
		}
	}
	var ids []string
	for _, invocation := range calls {
		call := invocation.Call
		if call == nil || call.HasUnresolvedTarget() {
			continue
		}
		if _, known := pass.callees[call.To]; known {
			continue
		}
		if _, err := basetypes.ParseNativeID(call.To); err == nil {
			ids = append(ids, call.To)
			pass.callees[call.To] = nil
		}
	}
	if len(pass.callees) == 0 {
		return calls, nil
	}
	if len(ids) > 0 {
		nodes, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, pass.graph, ids)
		if err != nil {
			return nil, err
		}
		for id, node := range nodes {
			pass.callees[id] = node
		}
	}
	bound := append([]Invocation(nil), calls...)
	for i := range bound {
		if bound[i].Call != nil {
			bound[i].Callee = pass.callees[bound[i].Call.To]
		}
	}
	return bound, nil
}

// modelForCall applies the same catalog selection to receiver dependencies discovered during the pass.
func (pass *materializer) modelForCall(call *basetypes.Edge) *basetypes.ContentModel {
	if call == nil {
		return nil
	}
	return modelForInvocation(Invocation{Call: call, Callee: pass.callees[call.To]})
}

// materializeInvocation applies one call site's model and records coverage only after all of its work succeeds.
func (pass *materializer) materializeInvocation(ctx context.Context, invocation Invocation, covered Coverage) error {
	model := modelForInvocation(invocation)
	if model == nil || !supportedModel(model) || !modelInputsAvailable(invocation, model) {
		return nil
	}
	if !invocation.calleeIdentity().IsResolved {
		if model.RequiresDefaultReceiver {
			known, err := pass.defaultReceiver(ctx, invocation)
			if err != nil {
				return err
			}
			if !known {
				return pass.bindStateDependencies(ctx, invocation)
			}
		}
		return nil
	}
	available, err := pass.modelInputsAvailable(ctx, invocation, model)
	if err != nil || !available {
		return err
	}
	valid, err := pass.invocationValuesValid(ctx, invocation)
	if err != nil || !valid {
		return err
	}
	knownOrigins, err := pass.requiredOrigins(ctx, invocation, model.RequiredOrigins, 1)
	if err != nil {
		return err
	}
	if !knownOrigins {
		return pass.bindStateDependencies(ctx, invocation)
	}
	if model.RequiresDefaultReceiver {
		known, err := pass.defaultReceiver(ctx, invocation)
		if err != nil {
			return err
		}
		if !known {
			return pass.bindStateDependencies(ctx, invocation)
		}
	}
	if err := pass.apply(ctx, invocation, model); err != nil {
		return err
	}
	if err := pass.retainReceiverContent(ctx, invocation, model); err != nil {
		return err
	}
	for _, result := range invocation.Results {
		fact := basetypes.DataflowFactFromEdge(result)
		if !fact.HasReturnIndex || !containsSlot(model.CompleteReturns, fact.ReturnIndex) {
			continue
		}
		if err := pass.coverReturn(ctx, result, model); err != nil {
			return err
		}
		covered[basetypes.StableEdgeSignature(result)] = true
	}
	return nil
}

// isRecordedBudget distinguishes a locally incomplete unit from fatal backend and context errors.
func isRecordedBudget(err error) bool {
	var budget *resolver.ValueBindingBudgetError
	return errors.As(err, &budget) && budget.Recorded
}

// budgetError persists one local truncation before exposing it to the invocation boundary.
func (pass *materializer) budgetError(budget *resolver.ValueBindingBudgetError) error {
	if pass.policy.RecordBudget == nil {
		return budget
	}
	if err := pass.policy.RecordBudget(budget); err != nil {
		return err
	}
	budget.Recorded = true
	return budget
}

// invocationValuesValid prevents incomplete or foreign scope facts from suppressing conservative fallback.
func (pass *materializer) invocationValuesValid(ctx context.Context, invocation Invocation) (bool, error) {
	if invocation.Call == nil || pass.policy.ValuesMatchOwner == nil {
		return false, nil
	}
	values := []string{invocation.Call.From}
	for _, argument := range invocation.Arguments {
		values = append(values, argument.From)
	}
	for _, result := range invocation.Results {
		values = append(values, result.To)
	}
	values = append(values, basetypes.CallReceiverValues(invocation.Call.Meta)...)
	values = append(values, basetypes.CallReceiverContentValues(invocation.Call.Meta)...)
	return pass.policy.ValuesMatchOwner(ctx, invocation.Call.From, values)
}

// modelForInvocation requires a resolved exact package, receiver and declared signature.
func modelForInvocation(invocation Invocation) *basetypes.ContentModel {
	call := invocation.Call
	if call == nil {
		return nil
	}
	target := invocation.calleeIdentity()
	if !target.IsResolved {
		return typedUnresolvedReceiverModel(call, target)
	}
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return nil
	}
	if target.SystemLayer == basetypes.SystemLayerBuiltin {
		name := target.Name
		if target.TypeName != "" {
			name = target.TypeName + "." + name
		}
		declaration, ok := builtin.LookupCallable(target.Language, name, target.NodeKind)
		arity, _ := builtin.LookupArity(target.Language, name, target.NodeKind)
		if !ok || call.ArgCount == nil || !call.ArgCount.IsExact() || arity == nil || !arity.Contains(call.ArgCount.Min) {
			return nil
		}
		return declaration.ContentModel
	}
	standard := target.SystemLayer == basetypes.SystemLayerStdlib || call.TargetModuleClass == basetypes.ModuleStandardLibrary
	if !standard && call.TargetModuleClass != basetypes.ModuleDependency {
		return nil
	}
	var model *basetypes.ContentModel
	var arity *basetypes.ArityRange
	if target.NodeKind == basetypes.KindMethod {
		if !standard {
			method, ok := externalapi.LookupReceiverMethod(target.Language, target.PkgName, target.TypeName, target.Name)
			if !ok {
				return nil
			}
			model, arity = method.ContentModel, method.ArgCount
		} else {
			method, ok := stdlib.LookupReceiverMethod(target.Language, target.PkgName, target.TypeName, target.Name)
			if !ok {
				return nil
			}
			method, ok = stdlib.MatchMethod(method, callshape.FromEdge(call))
			if !ok {
				return nil
			}
			model, arity = method.ContentModel, method.ArgCount
		}
	} else {
		if !standard {
			function, ok := externalapi.LookupFunction(target.Language, target.PkgName, target.Name)
			if !ok {
				return nil
			}
			model, arity = function.ContentModel, function.ArgCount
		} else {
			function, ok := stdlib.LookupFunction(target.Language, target.PkgName, target.Name)
			if !ok {
				return nil
			}
			function, ok = stdlib.MatchFunction(function, callshape.FromEdge(call))
			if !ok {
				return nil
			}
			model, arity = function.ContentModel, function.ArgCount
		}
	}
	if call.ArgCount == nil || !call.ArgCount.IsExact() || arity == nil || !arity.Contains(call.ArgCount.Min) {
		return nil
	}
	return model
}

// typedUnresolvedReceiverModel recognizes only imported API methods with exact typed receiver evidence.
func typedUnresolvedReceiverModel(call *basetypes.Edge, target basetypes.ToNode) *basetypes.ContentModel {
	if call == nil || target.NodeKind != basetypes.KindMethod || call.TargetModuleClass != basetypes.ModuleDependency ||
		call.Meta[basetypes.MetaCandidate] == true || call.Meta[basetypes.MetaReceiverEvidence] != basetypes.ReceiverEvidenceTyped {
		return nil
	}
	packagePath, _ := call.Meta[basetypes.MetaImportPath].(string)
	receiverType, _ := call.Meta[basetypes.MetaReceiverType].(string)
	methodName := target.SymbolName()
	if packagePath == "" || receiverType == "" || methodName == "" {
		return nil
	}
	language := target.Language
	if language == "" {
		language, _ = call.Meta[basetypes.MetaModuleLanguage].(string)
	}
	method, ok := externalapi.LookupReceiverMethod(language, packagePath, receiverType, methodName)
	if !ok || call.ArgCount == nil || !call.ArgCount.IsExact() || method.ArgCount == nil || !method.ArgCount.Contains(call.ArgCount.Min) {
		return nil
	}
	return method.ContentModel
}

// HasCallContentModel reports whether a call has an exact catalog identity and arity.
// It allows finite model effects to run without opting the caller into opaque fallback.
func HasCallContentModel(call *basetypes.Edge, callee *basetypes.Node) bool {
	return modelForInvocation(Invocation{Call: call, Callee: callee}) != nil
}

// supportedModel avoids discharging a partially executable model.
func supportedModel(model *basetypes.ContentModel) bool {
	for _, effect := range model.Effects {
		if effect.From.Kind == basetypes.ContentPortExternal && effect.To.Kind == basetypes.ContentPortReturn {
			continue
		}
		if effect.From.Kind == basetypes.ContentPortExternal && effect.To.Kind == basetypes.ContentPortArgument && effect.To.Field == basetypes.ContentStorageField {
			continue
		}
		input := effect.From.Kind == basetypes.ContentPortArgument || effect.From.Kind == basetypes.ContentPortReceiver
		if input && effect.To.Kind == basetypes.ContentPortReturn && effect.To.Field == "" {
			continue
		}
		if input && effect.From.Field == "" && (effect.To.Kind == basetypes.ContentPortArgument || effect.To.Kind == basetypes.ContentPortReceiver) && effect.To.Field == basetypes.ContentStorageField {
			continue
		}
		return false
	}
	return true
}

// containsSlot preserves zero-based result identity without inferring missing slots.
func containsSlot(slots []int, position int) bool {
	for _, slot := range slots {
		if slot == position {
			return true
		}
	}
	return false
}

// admit shares the unchanged caller state bound across model-produced operations.
func (pass *materializer) admit(owner string) error {
	if pass.policy.Admit != nil {
		return pass.policy.Admit(owner)
	}
	limits := valueflow.DefaultLimits()
	var err error
	if pass.policy.Limits != nil {
		limits, err = pass.policy.Limits(owner)
	}
	if err != nil {
		return err
	}
	limits, err = valueflow.NormalizeLimits(limits)
	if err != nil {
		return err
	}
	if pass.used[owner] >= limits.MaxStates {
		diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueBindingBudget, Symbol: owner, NodeID: owner,
			Message: "external call materialization exceeded the caller value-flow state bound", Count: 1}
		if call := pass.activeCall; call != nil && call.From == owner {
			diagnostic.FilePath, diagnostic.Line, diagnostic.Column = call.SourceFile, call.Line, call.SourceCol
		}
		budget := &resolver.ValueBindingBudgetError{Operation: "external_call_materialization", Diagnostic: diagnostic,
			LimitName: "local_value_flow_state", Observed: pass.used[owner] + 1, Limit: limits.MaxStates}
		return pass.budgetError(budget)
	}
	pass.used[owner]++
	return nil
}
