package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// asyncDeferredContract distinguishes stored callbacks, activation and final-return consumption.
func asyncDeferredContract(target basetypes.ToNode) (int, bool, bool) {
	if !target.IsResolved || target.SystemLayer != basetypes.SystemLayerStdlib {
		return 0, false, false
	}
	if target.NodeKind == basetypes.KindMethod {
		method, _ := stdlib.LookupReceiverMethod(target.Language, target.PkgName, target.TypeName, target.Name)
		return 0, method.AsyncStartsReceiver, method.AsyncReturnsReceiverCallback
	}
	function, _ := stdlib.LookupFunction(target.Language, target.PkgName, target.Name)
	return function.AsyncDeferredCallbackArgument, false, false
}

// materializeAsyncDeferred stores actual callback identity separately from executing its return boundary.
func materializeAsyncDeferred(ctx context.Context, graph graph_store.ContextGraphWriter, returns, arguments []*basetypes.Edge, policy asyncReceiverContext) error {
	var selected []*basetypes.Edge
	for _, argument := range arguments {
		position, _, _ := asyncDeferredContract(policy.callee(argument.To))
		if actual, ok := argPositionFromMeta(argument.Meta); ok && actual == position && position > 0 {
			selected = append(selected, argument)
		}
	}
	targets, err := calltarget.CallableArgumentTargets(ctx, graph, selected)
	if err != nil {
		return err
	}
	for _, result := range returns {
		position, _, _ := asyncDeferredContract(policy.callee(result.From))
		if position == 0 {
			continue
		}
		if err := registerAsyncDeferred(ctx, graph, result, asyncCallbackBindings{arguments: selected, targets: targets, position: position, policy: policy}); err != nil {
			return err
		}
	}
	for _, result := range returns {
		_, _, consume := asyncDeferredContract(policy.callee(result.From))
		if consume {
			if err := consumeAsyncDeferred(ctx, graph, result, policy); err != nil {
				return err
			}
		}
	}
	return nil
}

// registerAsyncDeferred persists a constructor's exact callback identity without emitting a callback return.
func registerAsyncDeferred(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, bindings asyncCallbackBindings) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	call := *result
	call.From = caller
	for _, argument := range bindings.arguments {
		target := bindings.targets[basetypes.EdgeKeyOf(argument)]
		if target == "" || !asyncPayloadMatches(&call, argument, result.From, bindings.position) {
			continue
		}
		if result.Meta[basetypes.MetaAsyncCallbackTarget] == target {
			continue
		}
		valid, err := asyncValuesMatchOwner(ctx, graph, caller, []string{target, result.To})
		if err != nil || !valid {
			return err
		}
		limit, err := asyncCallerLimit(caller, bindings.policy.limits)
		if err != nil {
			return err
		}
		if bindings.policy.counts[caller] >= limit {
			budget := valueBindingBudgetError("async_deferred_callback_binding", locationBudgetDiagnostic(result, caller, target, "async deferred callback binding exceeded the caller limit"), "async_bindings_per_callable", bindings.policy.counts[caller], limit)
			handled, recordErr := handleValueBindingBudget(bindings.policy.recordBudget, budget)
			if recordErr != nil {
				return recordErr
			}
			if !handled {
				return budget
			}
			break
		}
		edge := graph_store.CloneEdge(result)
		edge.Meta[basetypes.MetaAsyncCallbackTarget] = target
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
		*result = *edge
		bindings.policy.counts[caller]++
		if _, err := graph.RemoveEdgeContext(ctx, argument.From, argument.To, argument.Kind); err != nil {
			return err
		}
	}
	return nil
}

// consumeAsyncDeferred requires an actual same-instance activation before reading its final callback value.
func consumeAsyncDeferred(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, policy asyncReceiverContext) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	limit, err := asyncCallerLimit(caller, policy.limits)
	if err != nil {
		return err
	}
	for _, receiver := range basetypes.CallReceiverValues(result.Meta) {
		active, err := asyncReceiverActivated(ctx, graph, result, receiver)
		if err != nil {
			return err
		}
		if !active {
			continue
		}
		if err := consumeAsyncDeferredReceiver(ctx, graph, result, asyncDeferredReceiver{receiver: receiver, caller: caller, limit: limit, policy: policy}); err != nil {
			return err
		}
	}
	return nil
}

type asyncDeferredReceiver struct {
	receiver string
	caller   string
	limit    int
	policy   asyncReceiverContext
}

// consumeAsyncDeferredReceiver follows only persisted constructor identities of this exact object.
func consumeAsyncDeferredReceiver(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, binding asyncDeferredReceiver) error {
	constructors, err := graph_store.ReadInEdgesStrict(ctx, graph, binding.receiver)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, constructor := range constructors {
		position, _, _ := asyncDeferredContract(binding.policy.callee(constructor.From))
		target, _ := constructor.Meta[basetypes.MetaAsyncCallbackTarget].(string)
		if constructor.Kind != basetypes.EdgeReturnsTo || position == 0 || target == "" || seen[target] {
			continue
		}
		seen[target] = true
		if binding.policy.counts[binding.caller] >= binding.limit {
			budget := valueBindingBudgetError("async_deferred_receiver_binding", locationBudgetDiagnostic(result, binding.caller, target, "async deferred receiver binding exceeded the caller limit"), "async_bindings_per_callable", binding.policy.counts[binding.caller], binding.limit)
			handled, recordErr := handleValueBindingBudget(binding.policy.recordBudget, budget)
			if recordErr != nil {
				return recordErr
			}
			if !handled {
				return budget
			}
			break
		}
		admitted, err := addAsyncCallbackInvocation(ctx, graph, result, target)
		if err != nil {
			return err
		}
		if !admitted {
			continue
		}
		binding.policy.counts[binding.caller]++
		if _, err := graph.RemoveEdgeContext(ctx, result.From, result.To, result.Kind); err != nil {
			return err
		}
	}
	return nil
}

// asyncReceiverActivated requires an actual earlier lifecycle call on the same recorded receiver.
func asyncReceiverActivated(ctx context.Context, graph graph_store.ContextReader, result *basetypes.Edge, receiver string) (bool, error) {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	calls, err := graph_store.ReadOutEdgesStrict(ctx, graph, caller)
	if err != nil {
		return false, err
	}
	for _, call := range calls {
		if call.Kind != basetypes.EdgeCalls || call.HasUnresolvedTarget() || call.SourceFile != result.SourceFile || call.Line > result.Line || call.Line == result.Line && call.SourceCol >= result.SourceCol {
			continue
		}
		for _, value := range basetypes.CallReceiverValues(call.Meta) {
			if value != receiver {
				continue
			}
			target := call.TargetIdentity()
			if target.ID == "" {
				node, err := graph_store.ReadNodeStrict(ctx, graph, call.To)
				if err != nil {
					return false, err
				}
				if node != nil {
					target = node.IdentityTarget()
				}
			}
			if _, starts, _ := asyncDeferredContract(target); starts {
				return true, nil
			}
			break
		}
	}
	return false, nil
}
