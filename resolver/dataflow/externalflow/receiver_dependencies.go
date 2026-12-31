package externalflow

import (
	"context"
	"sort"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// receiverCallsPreserveState includes void calls that have no parser-generated mutable output node.
func (pass *materializer) receiverCallsPreserveState(ctx context.Context, use *basetypes.Edge, object string) (bool, error) {
	clean := true
	calls, err := pass.receiverStateMutations(ctx, use, object)
	if err != nil {
		return false, err
	}
	for _, mutation := range calls {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		call := mutation.invocation.Call
		if call == nil || !mutation.crossOwner && call.SourceFile != "" && call.SourceFile != use.SourceFile {
			continue
		}
		known := call.SourceFile != "" && call.Line > 0 && call.SourceCol > 0 && use.Line > 0 && use.SourceCol > 0
		if !mutation.crossOwner {
			if call.From != use.From {
				continue
			}
			if known && !beforePosition(call.Line, call.SourceCol, use.Line, use.SourceCol) && call.Meta[basetypes.MetaLoopDepth] == nil {
				continue
			}
		}
		if err := pass.admit(use.From); err != nil {
			return false, err
		}
		model := pass.modelForCall(call)
		if known && model != nil && model.PreservesReceiverState && len(model.RequiredOrigins) == 0 {
			continue
		}
		clean = false
		if err := pass.noteReceiverMutation(use, mutation.invocation, object, mutation.sources); err != nil {
			return false, err
		}
	}
	return clean, nil
}

// noteReceiverMutation retains actual replacement arguments as well as the affected object.
func (pass *materializer) noteReceiverMutation(use *basetypes.Edge, mutation Invocation, object string, sources []string) error {
	if err := pass.noteStateDependency(use, object); err != nil {
		return err
	}
	for _, source := range sources {
		if err := pass.noteStateDependency(use, source); err != nil {
			return err
		}
	}
	return nil
}

// noteStateDependency retains actual pre-use configuration writes under the existing owner budget.
func (pass *materializer) noteStateDependency(call *basetypes.Edge, source string) error {
	key := basetypes.StableEdgeSignature(call)
	if pass.stateDependencies[key] == nil {
		pass.stateDependencies[key] = map[string]bool{}
	}
	if pass.stateDependencies[key][source] {
		return nil
	}
	if err := pass.admit(call.From); err != nil {
		return err
	}
	pass.stateDependencies[key][source] = true
	return nil
}

// bindStateDependencies preserves the actual receiver and known parent configuration
// without declaring a library execution order or upgrading candidate state.
func (pass *materializer) bindStateDependencies(ctx context.Context, invocation Invocation) error {
	var sources []string
	for source := range pass.stateDependencies[basetypes.StableEdgeSignature(invocation.Call)] {
		sources = append(sources, source)
	}
	sources = append(sources, basetypes.CallReceiverContentValues(invocation.Call.Meta)...)
	sources = uniqueReceiverValues(sources)
	sort.Strings(sources)
	for _, source := range sources {
		for _, result := range invocation.Results {
			if source == result.To {
				continue
			}
			valid, err := pass.validValues(ctx, invocation.Call.From, source, result.To)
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
			edge.From, edge.Kind = source, basetypes.EdgeValueFlow
			edge.Meta = callbackMetadata(edge.Meta, invocation.Call.To)
			delete(edge.Meta, basetypes.MetaOpaqueCallbackInvocation)
			edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
				return err
			}
			if err := AddOpaqueDiagnostic(ctx, pass.graph, invocation.Call, result.To); err != nil {
				return err
			}
		}
	}
	return nil
}
