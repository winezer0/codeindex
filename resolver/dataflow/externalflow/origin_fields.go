package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type actualOriginInput struct {
	object string
	field  *basetypes.Edge
	values []string
}

// actualOriginInput selects a direct actual value or one uniquely identified producer-field read.
func (pass *materializer) actualOriginInput(ctx context.Context, use Invocation, condition basetypes.ContentOrigin) (actualOriginInput, bool, error) {
	if use.Call == nil {
		return actualOriginInput{}, false, nil
	}
	values := identitySources(use, condition.Port)
	if len(values) != 1 || condition.Port.Field != "" || condition.Port.Parameter != 0 {
		return actualOriginInput{}, false, nil
	}
	if condition.ResultField == "" {
		return actualOriginInput{object: values[0]}, true, nil
	}
	return pass.producerFieldInput(ctx, use.Call, values[0], condition.ResultField)
}

// producerFieldInput follows only a bounded unique chain of actual owned value copies.
func (pass *materializer) producerFieldInput(ctx context.Context, use *basetypes.Edge, value, field string) (actualOriginInput, bool, error) {
	input := actualOriginInput{}
	seen := map[string]bool{}
	for range basetypes.MaxContentOriginDepth {
		if seen[value] {
			return actualOriginInput{}, false, nil
		}
		seen[value] = true
		input.values = append(input.values, value)
		edge, known, err := pass.singleOriginInputEdge(ctx, use, value)
		if err != nil || !known {
			return actualOriginInput{}, false, err
		}
		if originFieldRead(use, edge, field) {
			input.object, input.field = edge.From, edge
			return input, true, nil
		}
		if !originValueCopy(use, edge) {
			return actualOriginInput{}, false, nil
		}
		value = edge.From
	}
	return actualOriginInput{}, false, nil
}

// singleOriginInputEdge rejects mutable, ambiguous or foreign values before following a copy.
func (pass *materializer) singleOriginInputEdge(ctx context.Context, use *basetypes.Edge, value string) (*basetypes.Edge, bool, error) {
	if err := pass.admit(use.From); err != nil {
		return nil, false, err
	}
	clean, err := pass.defaultWrites(ctx, use, value)
	if err != nil || !clean {
		return nil, false, err
	}
	node, err := graph_store.ReadNodeStrict(ctx, pass.graph, value)
	if err != nil || node == nil || node.Kind == basetypes.KindParam || len(basetypes.ValuePossibleObjects(node.Meta)) > 1 {
		return nil, false, err
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, value)
	if err != nil {
		return nil, false, err
	}
	var selected *basetypes.Edge
	var alternatives []*basetypes.Edge
	for _, edge := range incoming {
		if edge.Kind != basetypes.EdgeValueFlow {
			continue
		}
		alternatives = append(alternatives, edge)
		selected = edge
	}
	if len(alternatives) > 1 {
		return pass.boundFieldInputEdge(ctx, use, alternatives)
	}
	if selected == nil {
		return nil, false, nil
	}
	valid, err := pass.validValues(ctx, use.From, selected.From, selected.To)
	return selected, valid, err
}

// originValueCopy accepts a plain proven value assignment, excluding field accesses and uncertain effects.
func originValueCopy(use, edge *basetypes.Edge) bool {
	assumption, _ := edge.Meta[basetypes.MetaValueAssumption].(string)
	field, _ := edge.Meta[basetypes.MetaFieldPath].(string)
	return edge.From != "" && assumption == "" && field == "" && edge.Meta[basetypes.MetaContainerKey] == nil &&
		edge.Meta[basetypes.MetaCandidate] != true && edge.Meta[basetypes.MetaValueProof] != basetypes.ValueProofCandidate &&
		edge.Meta[basetypes.MetaCallerCallable] == use.From && edge.SourceFile == use.SourceFile && edge.Line > 0 && edge.SourceCol > 0 &&
		beforePosition(edge.Line, edge.SourceCol, use.Line, use.SourceCol)
}

// originFieldRead requires an actual owned property read before consumption, retaining unknown keys.
func originFieldRead(use, edge *basetypes.Edge, field string) bool {
	return edge.From != "" && edge.Meta[basetypes.MetaCallerCallable] == use.From && edge.SourceFile != "" && edge.SourceFile == use.SourceFile &&
		edge.Line > 0 && edge.SourceCol > 0 && beforePosition(edge.Line, edge.SourceCol, use.Line, use.SourceCol) && contentFieldMatches(edge.Meta, field) &&
		originFieldEvidence(edge.Meta)
}

// originFieldEvidence preserves uncertainty unrelated to the missing-definition field operation.
func originFieldEvidence(meta map[string]any) bool {
	if len(basetypes.ValuePossibleObjects(meta)) > 1 {
		return false
	}
	assumption, _ := meta[basetypes.MetaValueAssumption].(string)
	if assumption == basetypes.ValueAssumptionOpaqueField {
		return true
	}
	model, _ := meta[basetypes.MetaContentModel].(string)
	return assumption == "" && model != "" && meta[basetypes.MetaValueProof] == basetypes.ValueProofVerified && meta[basetypes.MetaCandidate] != true
}

// producerFieldKnown proves the declared producer field and all of its current model prerequisites.
func (pass *materializer) producerFieldKnown(ctx context.Context, origin Invocation, field string, horizon originHorizon) (bool, error) {
	model := modelForInvocation(origin)
	if model == nil || !supportedModel(model) || !modelInputsAvailable(origin, model) || !declaresExternalField(model, field) {
		return false, nil
	}
	available, err := pass.modelInputsAvailable(ctx, origin, model)
	if err != nil || !available {
		return false, err
	}
	horizon.depth++
	known, err := pass.requiredOriginsAt(ctx, origin, model.RequiredOrigins, horizon)
	if err != nil || !known || !model.RequiresDefaultReceiver {
		return known, err
	}
	known, err = pass.defaultReceiver(ctx, origin)
	if err != nil || !known {
		return false, err
	}
	for _, value := range basetypes.CallReceiverValues(origin.Call.Meta) {
		clean, err := pass.originHorizonUnchanged(ctx, horizon.call, origin.Call, value)
		if err != nil || !clean {
			return false, err
		}
	}
	return true, nil
}

// declaresExternalField accepts only the explicitly declared zero-slot property content effect.
func declaresExternalField(model *basetypes.ContentModel, field string) bool {
	for _, effect := range model.Effects {
		if effect.From.Kind == basetypes.ContentPortExternal && effect.To.Kind == basetypes.ContentPortReturn && effect.To.Position == 0 && effect.To.Field == field {
			return true
		}
	}
	return false
}
