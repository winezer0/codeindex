package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// OpaqueArgumentMayFlowToReturn reports whether conservative call fallback must
// retain one actual argument as a possible dependency of one actual result.
// A complete exact catalog model can rule out dependencies that its effects do
// not declare, but only for argument and result facts bound to that invocation.
func OpaqueArgumentMayFlowToReturn(call *basetypes.Edge, callee *basetypes.Node, argument, result *basetypes.Edge) bool {
	model := modelForInvocation(Invocation{Call: call, Callee: callee})
	if model == nil || !supportedModel(model) || argument == nil || result == nil ||
		argument.Kind != basetypes.EdgeArgOf || result.Kind != basetypes.EdgeReturnsTo ||
		!SameInvocation(call, argument) || !SameInvocation(call, result) ||
		bindingConflicts(call, argument) || bindingConflicts(call, result) {
		return true
	}
	argumentFact := basetypes.DataflowFactFromEdge(argument)
	resultFact := basetypes.DataflowFactFromEdge(result)
	if !argumentFact.HasArgIndex || argumentFact.ArgIndex <= 0 || !resultFact.HasReturnIndex ||
		!containsSlot(model.CompleteReturns, resultFact.ReturnIndex) {
		return true
	}

	start := basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: argumentFact.ArgIndex}
	queue := []basetypes.ContentPort{start}
	seen := map[basetypes.ContentPort]bool{start: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, effect := range model.Effects {
			if !contentPortMayOverlap(effect.From, current) {
				continue
			}
			if effect.To.Kind == basetypes.ContentPortReturn {
				if effect.To.Position == resultFact.ReturnIndex {
					return true
				}
				continue
			}
			if effect.To.Kind != basetypes.ContentPortArgument && effect.To.Kind != basetypes.ContentPortReceiver {
				continue
			}
			if !seen[effect.To] {
				seen[effect.To] = true
				queue = append(queue, effect.To)
			}
		}
	}
	return false
}

// ConstrainOpaqueReturn marks the argument-independent boundary of one exact
// complete modeled return while keeping its existing candidate proof intact.
func ConstrainOpaqueReturn(ctx context.Context, graph graph_store.ContextGraphWriter, call *basetypes.Edge, callee *basetypes.Node, result *basetypes.Edge) (bool, error) {
	model := modelForInvocation(Invocation{Call: call, Callee: callee})
	if graph == nil || model == nil || !supportedModel(model) || len(model.RequiredOrigins) != 0 ||
		result == nil || result.Kind != basetypes.EdgeReturnsTo ||
		result.Meta[basetypes.MetaValueAssumption] != basetypes.ValueAssumptionOpaqueCall ||
		result.Meta[basetypes.MetaCandidate] != true || !SameInvocation(call, result) || !returnHasAdmittedModel(result, model) {
		return false, nil
	}
	fact := basetypes.DataflowFactFromEdge(result)
	if !fact.HasReturnIndex || !containsSlot(model.CompleteReturns, fact.ReturnIndex) {
		return false, nil
	}
	edge := graphcopy.CloneEdge(result)
	if edge.Meta == nil {
		edge.Meta = map[string]any{}
	}
	edge.Meta[basetypes.MetaIndependentReturn] = true
	edge.Meta[basetypes.MetaContentModel] = model.ID
	edge.Meta[basetypes.MetaContentModelVersion] = model.Version
	edge.Meta[basetypes.MetaCandidate] = true
	edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
	if err := graph.AddEdgeContext(ctx, edge); err != nil {
		return false, err
	}
	if err := graph.PersistEdgeAttributesContext(ctx, edge); err != nil {
		return false, err
	}
	return true, nil
}

// returnHasAdmittedModel distinguishes an exact catalog identity from a model
// whose invocation-specific preconditions have actually been proved.
func returnHasAdmittedModel(result *basetypes.Edge, model *basetypes.ContentModel) bool {
	return result != nil && model != nil && result.Meta[basetypes.MetaContentModel] == model.ID &&
		result.Meta[basetypes.MetaContentModelVersion] == model.Version && result.Meta[basetypes.MetaIndependentReturn] == true
}

// contentPortMayOverlap handles whole-value and field-qualified ports while
// keeping argument positions and callback parameters distinct when declared.
func contentPortMayOverlap(effect, value basetypes.ContentPort) bool {
	if effect.Kind != value.Kind {
		return false
	}
	if effect.Kind == basetypes.ContentPortArgument && !effect.AllArguments && effect.Position != value.Position {
		return false
	}
	if effect.Kind != basetypes.ContentPortArgument && effect.Position != 0 && value.Position != 0 && effect.Position != value.Position {
		return false
	}
	if effect.Field != "" && value.Field != "" && effect.Field != value.Field {
		return false
	}
	return effect.Parameter == 0 || value.Parameter == 0 || effect.Parameter == value.Parameter
}
