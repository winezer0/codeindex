package dataflow

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// asyncCommunication accepts exact standard-library handle communication contracts.
func asyncCommunication(target basetypes.ToNode) basetypes.AsyncCommunicationProtocol {
	if !target.IsResolved || target.SystemLayer != basetypes.SystemLayerStdlib || target.NodeKind != basetypes.KindFunction {
		return basetypes.AsyncCommunicationProtocol{}
	}
	function, _ := stdlib.LookupFunction(target.Language, target.PkgName, target.Name)
	return function.AsyncCommunication
}

// materializeAsyncCommunication reuses actual calls, lexical callbacks and parameter/return boundaries.
func materializeAsyncCommunication(ctx context.Context, graph graph_store.ContextGraphWriter, arguments []*basetypes.Edge, policy asyncReceiverContext) error {
	var callbackArguments []*basetypes.Edge
	protocols := make(map[string]basetypes.AsyncCommunicationProtocol)
	for _, argument := range arguments {
		protocol := asyncCommunication(policy.callee(argument.To))
		if protocol.HandleArgument > 0 {
			protocols[argument.To] = protocol
		}
		if position, ok := argPositionFromMeta(argument.Meta); ok && position == protocol.CallbackArgument && position > 0 {
			callbackArguments = append(callbackArguments, argument)
		}
	}
	if len(protocols) == 0 {
		return nil
	}
	targets, err := calltarget.CallableArgumentTargets(ctx, graph, callbackArguments)
	if err != nil {
		return err
	}
	calls, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCalls)
	if err != nil {
		return err
	}
	var admittedCalls []*basetypes.Edge
	for call := range calls {
		if _, supported := protocols[call.To]; supported {
			admittedCalls = append(admittedCalls, call)
		}
	}
	for _, call := range admittedCalls {
		if err := materializeAsyncCommunicationCall(ctx, graph, call, asyncCommunicationBindings{arguments: arguments, targets: targets, policy: policy, protocol: protocols[call.To]}); err != nil {
			return err
		}
	}
	return nil
}

type asyncCommunicationBindings struct {
	arguments []*basetypes.Edge
	targets   map[basetypes.EdgeKey]string
	policy    asyncReceiverContext
	protocol  basetypes.AsyncCommunicationProtocol
}

// asyncCommunicationArgument selects an exact position at the actual standard-library call occurrence.
func asyncCommunicationArgument(call *basetypes.Edge, arguments []*basetypes.Edge, position int) *basetypes.Edge {
	if position <= 0 {
		return nil
	}
	for _, argument := range arguments {
		if asyncPayloadMatches(call, argument, call.To, position) {
			return argument
		}
	}
	return nil
}

// materializeAsyncCommunicationCall binds an explicit task handle or an explicit join output.
func materializeAsyncCommunicationCall(ctx context.Context, graph graph_store.ContextGraphWriter, call *basetypes.Edge, bindings asyncCommunicationBindings) error {
	protocol := bindings.protocol
	handle := asyncCommunicationArgument(call, bindings.arguments, protocol.HandleArgument)
	if handle == nil {
		return nil
	}
	limit, err := asyncCallerLimit(call.From, bindings.policy.limits)
	if err != nil {
		return err
	}
	if bindings.policy.counts[call.From] >= limit {
		budget := valueBindingBudgetError("async_communication_binding", locationBudgetDiagnostic(call, call.From, handle.From, "async communication binding exceeded the caller limit"), "async_bindings_per_callable", bindings.policy.counts[call.From], limit)
		handled, recordErr := handleValueBindingBudget(bindings.policy.recordBudget, budget)
		if recordErr != nil {
			return recordErr
		}
		if !handled {
			return budget
		}
		return nil
	}
	result := graph_store.CloneEdge(call)
	result.Kind, result.From, result.To = basetypes.EdgeReturnsTo, call.To, handle.From
	result.Meta[basetypes.MetaCallerCallable] = call.From
	result.Meta[basetypes.MetaReturnsToCall] = true
	result.Meta[basetypes.MetaReturnPosition] = 0
	if protocol.CallbackArgument > 0 {
		return materializeAsyncHandleCreation(ctx, graph, result, call, bindings)
	}
	output := asyncCommunicationArgument(call, bindings.arguments, protocol.ResultArgument)
	if output == nil {
		return nil
	}
	result.To = output.From
	admitted, err := addAsyncPayload(ctx, graph, handle, result)
	if err != nil || !admitted {
		return err
	}
	bindings.policy.counts[call.From]++
	return retireAsyncCommunicationArguments(ctx, graph, call, bindings.arguments)
}

// materializeAsyncHandleCreation projects only the catalog-selected callback and actual input argument.
func materializeAsyncHandleCreation(ctx context.Context, graph graph_store.ContextGraphWriter, result, call *basetypes.Edge, bindings asyncCommunicationBindings) error {
	protocol := bindings.protocol
	argument := asyncCommunicationArgument(call, bindings.arguments, protocol.CallbackArgument)
	if argument == nil {
		return nil
	}
	target := bindings.targets[basetypes.EdgeKeyOf(argument)]
	if target == "" {
		return nil
	}
	admitted, err := addAsyncCallbackInvocation(ctx, graph, result, target)
	if err != nil || !admitted {
		return err
	}
	bindings.policy.counts[call.From]++
	if input := asyncCommunicationArgument(call, bindings.arguments, protocol.InputArgument); input != nil {
		projected := graph_store.CloneEdge(input)
		projected.To = target
		projected.Meta[basetypes.MetaArgIndex] = protocol.InputParameter
		projected.Meta[basetypes.MetaCalleeTarget] = target
		parameter, err := positionalArgumentTarget(ctx, graph, projected, protocol.InputParameter)
		if err != nil {
			return err
		}
		if parameter == "" {
			return errors.New(basetypes.GapValueDefinitionMissing)
		}
		projected.To = parameter
		projected.Meta[basetypes.MetaAsyncCallbackInvocation] = true
		projected.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
		projected.Meta[basetypes.MetaCandidate] = true
		projected.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionAsync
		if err := graph.AddEdgeContext(ctx, projected); err != nil {
			return err
		}
	}
	if argument.From == target {
		if err := retireAsyncCallbackHandleInput(ctx, graph, call, argument, protocol.HandleArgument); err != nil {
			return err
		}
	}
	return retireAsyncCommunicationArguments(ctx, graph, call, bindings.arguments)
}

// retireAsyncCommunicationArguments removes replaced shared external-call hops.
func retireAsyncCommunicationArguments(ctx context.Context, graph graph_store.ContextGraphWriter, call *basetypes.Edge, arguments []*basetypes.Edge) error {
	for _, argument := range arguments {
		if argument.To != call.To || !sameCandidateCall(call, argument) {
			continue
		}
		if _, err := graph.RemoveEdgeContext(ctx, argument.From, argument.To, argument.Kind); err != nil {
			return err
		}
	}
	return nil
}
