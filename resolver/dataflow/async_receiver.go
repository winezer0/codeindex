package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type asyncReceiverContext struct {
	limits       AsyncLimitResolver
	counts       map[string]int
	recordBudget func(*resolver.ValueBindingBudgetError) error
	callees      map[string]basetypes.ToNode
}

// callee uses the declaration loaded for this binding pass, with a reader for historical IDs.
func (policy asyncReceiverContext) callee(id string) basetypes.ToNode {
	if target, present := policy.callees[id]; present {
		return target
	}
	return basetypes.ToNodeFromID(id)
}

// asyncReceiverPayload requires an exact resolved standard-library consumption protocol.
func asyncReceiverPayload(target basetypes.ToNode) bool {
	if !target.IsResolved || target.SystemLayer != basetypes.SystemLayerStdlib || target.NodeKind != basetypes.KindMethod {
		return false
	}
	method, _ := stdlib.LookupReceiverMethod(target.Language, target.PkgName, target.TypeName, target.Name)
	return method.AsyncPayloadReceiver
}

// materializeAsyncReceiver consumes only actual source-recorded receiver values at this call result.
func materializeAsyncReceiver(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, policy asyncReceiverContext) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	callSite, _ := result.Meta[basetypes.MetaCallSiteID].(string)
	if caller == "" || callSite == "" || result.Meta[basetypes.MetaReturnsToCall] != true || result.SourceFile == "" || result.Line <= 0 || result.SourceCol <= 0 {
		return nil
	}
	limit, err := asyncCallerLimit(caller, policy.limits)
	if err != nil {
		return err
	}
	for _, source := range basetypes.CallReceiverValues(result.Meta) {
		if policy.counts[caller] >= limit {
			budget := valueBindingBudgetError("async_receiver_binding", locationBudgetDiagnostic(result, caller, source, "async receiver binding exceeded the caller limit"), "async_bindings_per_callable", policy.counts[caller], limit)
			handled, recordErr := handleValueBindingBudget(policy.recordBudget, budget)
			if recordErr != nil {
				return recordErr
			}
			if !handled {
				return budget
			}
			break
		}
		admitted, err := addAsyncPayload(ctx, graph, &basetypes.Edge{From: source}, result)
		if err != nil {
			return err
		}
		if !admitted {
			continue
		}
		policy.counts[caller]++
		if err := retainAsyncReceiverResult(ctx, graph, result); err != nil {
			return err
		}
	}
	return nil
}

// retainAsyncReceiverResult preserves actual consumption identity without exposing a verified callable shortcut.
func retainAsyncReceiverResult(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge) error {
	replacement := graphcopy.CloneEdge(result)
	if replacement.Meta == nil {
		replacement.Meta = map[string]any{}
	}
	replacement.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	replacement.Meta[basetypes.MetaCandidate] = true
	replacement.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionAsync
	key := basetypes.EdgeKeyOf(result)
	return graph.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{{Edge: replacement, OldKey: &key, Original: result}})
}
