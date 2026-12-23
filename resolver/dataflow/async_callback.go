package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// asyncCallbackArgument requires an exact catalog contract for an invoked zero-argument callback.
func asyncCallbackArgument(target basetypes.ToNode) int {
	if !target.IsResolved || target.SystemLayer != basetypes.SystemLayerStdlib {
		return 0
	}
	if target.NodeKind == basetypes.KindMethod {
		method, _ := stdlib.LookupReceiverMethod(target.Language, target.PkgName, target.TypeName, target.Name)
		return method.AsyncCallbackArgument
	}
	function, _ := stdlib.LookupFunction(target.Language, target.PkgName, target.Name)
	return function.AsyncCallbackArgument
}

// materializeAsyncCallbacks binds actual callback returns to their own saved scheduling result.
func materializeAsyncCallbacks(ctx context.Context, graph graph_store.ContextGraphWriter, returns, arguments []*basetypes.Edge, policy asyncReceiverContext) error {
	var selected []*basetypes.Edge
	for _, argument := range arguments {
		if position := asyncCallbackArgument(basetypes.ToNodeFromID(argument.To)); position > 0 {
			if actual, ok := argPositionFromMeta(argument.Meta); ok && actual == position {
				selected = append(selected, argument)
			}
		}
	}
	targets, err := calltarget.CallableArgumentTargets(ctx, graph, selected)
	if err != nil {
		return err
	}
	for _, result := range returns {
		position := asyncCallbackArgument(basetypes.ToNodeFromID(result.From))
		if position == 0 {
			continue
		}
		if err := materializeAsyncCallbackResult(ctx, graph, result, asyncCallbackBindings{arguments: selected, targets: targets, position: position, policy: policy}); err != nil {
			return err
		}
	}
	return nil
}

type asyncCallbackBindings struct {
	arguments []*basetypes.Edge
	targets   map[basetypes.EdgeKey]string
	position  int
	policy    asyncReceiverContext
}

// materializeAsyncCallbackResult preserves invocation identity rather than treating function identity as its value.
func materializeAsyncCallbackResult(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, bindings asyncCallbackBindings) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	call := *result
	call.From = caller
	limit, err := asyncCallerLimit(caller, bindings.policy.limits)
	if err != nil {
		return err
	}
	for _, argument := range bindings.arguments {
		target := bindings.targets[basetypes.EdgeKeyOf(argument)]
		if target == "" || !asyncPayloadMatches(&call, argument, result.From, bindings.position) {
			continue
		}
		if bindings.policy.counts[caller] >= limit {
			budget := valueBindingBudgetError("async_callback_binding", locationBudgetDiagnostic(result, caller, argument.From, "async callback binding exceeded the caller limit"), "async_bindings_per_callable", bindings.policy.counts[caller], limit)
			handled, recordErr := handleValueBindingBudget(bindings.policy.recordBudget, budget)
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
		bindings.policy.counts[caller]++
		if _, err := graph.RemoveEdgeContext(ctx, argument.From, argument.To, argument.Kind); err != nil {
			return err
		}
		if _, err := graph.RemoveEdgeContext(ctx, result.From, result.To, result.Kind); err != nil {
			return err
		}
	}
	return nil
}

// addAsyncCallbackInvocation emits a catalog-proven execution boundary and its uncertain return payload.
func addAsyncCallbackInvocation(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, target string) (bool, error) {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	valid, err := asyncValuesMatchOwner(ctx, graph, caller, []string{target, result.To})
	if err != nil || !valid {
		return false, err
	}
	edge := graph_store.CloneEdge(result)
	edge.From = target
	edge.Meta[basetypes.MetaCalleeTarget] = target
	edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	edge.Meta[basetypes.MetaCandidate] = true
	edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionAsync
	edge.Meta[basetypes.MetaAsyncCallbackInvocation] = true
	edge.Origin = basetypes.OriginASTInferred
	if err := materializeLocalCaptureInvocation(ctx, graph, edge); err != nil {
		return false, err
	}
	return true, graph.AddEdgeContext(ctx, edge)
}
