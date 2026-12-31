package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type callbackPort struct {
	node     *basetypes.Node
	target   string
	position int
}

// opaqueCallbacks keeps possible external callback execution explicit without treating registration as verified execution.
func (pass *materializer) opaqueCallbacks(ctx context.Context, calls []Invocation) error {
	var arguments []*basetypes.Edge
	for _, call := range calls {
		arguments = append(arguments, call.Arguments...)
	}
	targets, err := calltarget.CallableArgumentTargets(ctx, pass.graph, arguments)
	if err != nil {
		return err
	}
	for _, invocation := range calls {
		pass.activeCall = invocation.Call
		if invocation.Call.Meta[basetypes.MetaOpaqueCallbackInvocation] == true {
			continue
		}
		for _, argument := range invocation.Arguments {
			target := targets[basetypes.EdgeKeyOf(argument)]
			if target == "" {
				continue
			}
			if err := pass.callbackInvocation(ctx, invocation, argument, target); err != nil {
				if isRecordedBudget(err) {
					continue
				}
				return err
			}
		}
	}
	return nil
}

// callbackInvocation binds one lexical callback under the unchanged caller callback limit.
func (pass *materializer) callbackInvocation(ctx context.Context, invocation Invocation, callback *basetypes.Edge, target string) error {
	valid, err := pass.validValues(ctx, invocation.Call.From, target, callback.From)
	if err != nil || !valid {
		return err
	}
	limit := basetypes.DefaultMaxAsyncBindings
	if pass.policy.CallbackLimit != nil {
		limit, err = pass.policy.CallbackLimit(invocation.Call.From)
	}
	if err != nil {
		return err
	}
	if pass.callbacks[invocation.Call.From] >= limit {
		call := invocation.Call
		budget := &resolver.ValueBindingBudgetError{
			Operation: "opaque_callback_binding",
			Diagnostic: basetypes.StageDiagnostic{Code: basetypes.GapValueBindingBudget, FilePath: call.SourceFile,
				Symbol: call.From, NodeID: call.From, Line: call.Line, Column: call.SourceCol,
				Message: "opaque callback binding exceeded the caller limit", Count: 1},
			LimitName: "async_bindings_per_callable", Observed: pass.callbacks[call.From] + 1, Limit: limit,
		}
		return pass.budgetError(budget)
	}
	pass.callbacks[invocation.Call.From]++
	call := graphcopy.CloneEdge(invocation.Call)
	call.SetTargetID(target)
	call.Meta = callbackMetadata(call.Meta, target)
	if err := pass.admit(call.From); err != nil {
		return err
	}
	if err := pass.graph.AddEdgeContext(ctx, call); err != nil {
		return err
	}
	if err := pass.callbackArguments(ctx, invocation, callback, target); err != nil {
		return err
	}
	if err := pass.callbackCapturedEffects(ctx, invocation, target); err != nil {
		return err
	}
	if err := pass.callbackDeferredReceiverEffects(ctx, invocation, target); err != nil {
		return err
	}
	return pass.callbackReturns(ctx, invocation, target)
}

// callbackArguments uses actual declared parameters and retains per-invocation frames for all possible input dependencies.
func (pass *materializer) callbackArguments(ctx context.Context, invocation Invocation, callback *basetypes.Edge, target string) error {
	parameters, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, target)
	if err != nil {
		return err
	}
	for _, parameter := range parameters {
		if parameter.Kind != basetypes.EdgeParamOf {
			continue
		}
		node, err := graph_store.ReadNodeStrict(ctx, pass.graph, parameter.From)
		if err != nil {
			return err
		}
		if node == nil || node.Kind != basetypes.KindParam || node.Meta[basetypes.MetaParameterKind] == basetypes.ParameterReceiver {
			continue
		}
		position := basetypes.DataflowFactFromEdge(&basetypes.Edge{Meta: map[string]any{basetypes.MetaArgIndex: node.Meta[basetypes.MetaPosition]}}).ArgIndex
		if !basetypes.IsKnownParameterIndex(position) {
			if err := pass.callbackPositionMissing(ctx, invocation, node.ID); err != nil {
				return err
			}
			continue
		}
		if err := pass.callbackParameter(ctx, invocation, callback, callbackPort{node, target, position}); err != nil {
			return err
		}
	}
	return nil
}

// callbackPositionMissing exposes an unbound slot on actual invocation endpoints.
func (pass *materializer) callbackPositionMissing(ctx context.Context, invocation Invocation, parameter string) error {
	call := invocation.Call
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: call.SourceFile,
		Symbol: call.From, NodeID: parameter, Line: call.Line, Column: call.SourceCol, Count: 1}
	ids := []string{call.From, parameter}
	ids = append(ids, basetypes.CallReceiverValues(call.Meta)...)
	for _, argument := range invocation.Arguments {
		if argument != nil {
			ids = append(ids, argument.From)
		}
	}
	for _, result := range invocation.Results {
		if result != nil {
			ids = append(ids, result.To)
		}
	}
	return persistCallValueDiagnostic(ctx, pass.graph, diagnostic, ids)
}

// callbackParameter conservatively admits other actual arguments as possible callback payloads.
func (pass *materializer) callbackParameter(ctx context.Context, invocation Invocation, callback *basetypes.Edge, port callbackPort) error {
	if err := AddOpaqueDiagnostic(ctx, pass.graph, invocation.Call, port.node.ID); err != nil {
		return err
	}
	for _, argument := range invocation.Arguments {
		if argument.From == callback.From {
			continue
		}
		valid, err := pass.validValues(ctx, invocation.Call.From, argument.From, port.node.ID)
		if err != nil {
			return err
		}
		if !valid {
			continue
		}
		if err := pass.admit(invocation.Call.From); err != nil {
			return err
		}
		edge := graphcopy.CloneEdge(argument)
		edge.SetTargetID(port.node.ID)
		edge.Meta = callbackMetadata(edge.Meta, port.target)
		edge.Meta[basetypes.MetaArgIndex] = port.position
		if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
	}
	for _, source := range basetypes.CallReceiverValues(invocation.Call.Meta) {
		if err := pass.callbackReceiverParameter(ctx, invocation.Call, source, port); err != nil {
			return err
		}
	}
	return nil
}

// callbackReceiverParameter preserves possible receiver-dependent event payloads at an actual registration.
func (pass *materializer) callbackReceiverParameter(ctx context.Context, call *basetypes.Edge, source string, port callbackPort) error {
	valid, err := pass.validValues(ctx, call.From, source, port.node.ID)
	if err != nil || !valid {
		return err
	}
	if err := pass.admit(call.From); err != nil {
		return err
	}
	edge := graphcopy.CloneEdge(call)
	edge.Kind, edge.From, edge.To = basetypes.EdgeArgOf, source, port.node.ID
	edge.Meta = callbackMetadata(call.Meta, port.target)
	edge.Meta[basetypes.MetaCallerCallable] = call.From
	edge.Meta[basetypes.MetaArgIndex] = port.position
	return pass.graph.AddEdgeContext(ctx, edge)
}

// callbackReturns retains possible callback return payloads without claiming an external completion protocol.
func (pass *materializer) callbackReturns(ctx context.Context, invocation Invocation, target string) error {
	for _, result := range invocation.Results {
		valid, err := pass.validValues(ctx, invocation.Call.From, target, result.To)
		if err != nil {
			return err
		}
		if !valid {
			continue
		}
		if err := pass.admit(invocation.Call.From); err != nil {
			return err
		}
		edge := graphcopy.CloneEdge(result)
		edge.From, edge.Meta = target, callbackMetadata(edge.Meta, target)
		if pass.policy.BindCapture != nil {
			if err := pass.policy.BindCapture(ctx, edge); err != nil {
				return err
			}
		}
		if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
		if err := AddOpaqueDiagnostic(ctx, pass.graph, invocation.Call, result.To); err != nil {
			return err
		}
	}
	return nil
}

// callbackMetadata marks a possible execution boundary while preserving its original source invocation identity.
func callbackMetadata(meta map[string]any, target string) map[string]any {
	meta = graphcopy.CloneMeta(meta)
	if meta == nil {
		meta = map[string]any{}
	}
	meta[basetypes.MetaCalleeTarget] = target
	meta[basetypes.MetaOpaqueCallbackInvocation] = true
	meta[basetypes.MetaValueProof], meta[basetypes.MetaCandidate] = basetypes.ValueProofCandidate, true
	meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCallback
	return meta
}

// AddOpaqueDiagnostic preserves an original unknown operation on its owner and actual visited value.
func AddOpaqueDiagnostic(ctx context.Context, graph graph_store.ContextGraphWriter, call *basetypes.Edge, value string) error {
	return addCallValueDiagnostic(ctx, graph, call, value, basetypes.GapOpaqueValueFlow)
}

// addCallValueDiagnostic records the original call site on its owner and affected value.
func addCallValueDiagnostic(ctx context.Context, graph graph_store.ContextGraphWriter, call *basetypes.Edge, value, code string) error {
	diagnostic := basetypes.StageDiagnostic{Code: code, FilePath: call.SourceFile,
		Symbol: call.From, NodeID: value, Line: call.Line, Column: call.SourceCol, Count: 1}
	return persistCallValueDiagnostic(ctx, graph, diagnostic, []string{call.From, value})
}

// persistCallValueDiagnostic attaches one provenance record to actual affected values.
func persistCallValueDiagnostic(ctx context.Context, graph graph_store.ContextGraphWriter, diagnostic basetypes.StageDiagnostic, ids []string) error {
	for _, id := range ids {
		if id == "" {
			continue
		}
		node, err := graph_store.ReadNodeStrict(ctx, graph, id)
		if err != nil {
			return err
		}
		if err := basetypes.AddValueFlowDiagnostic(node, diagnostic); err != nil {
			return err
		}
		if node != nil {
			if err := graph.AddNodeContext(ctx, node); err != nil {
				return err
			}
		}
	}
	return nil
}
