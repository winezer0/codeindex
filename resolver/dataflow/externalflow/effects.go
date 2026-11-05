package externalflow

import (
	"context"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// apply interprets only finite model operations over existing actual values.
func (pass *materializer) apply(ctx context.Context, invocation Invocation, model *basetypes.ContentModel) error {
	for _, effect := range model.Effects {
		if effect.To.Kind == basetypes.ContentPortArgument || effect.To.Kind == basetypes.ContentPortReceiver {
			if err := pass.transferOutput(ctx, invocation, effect, model); err != nil {
				return err
			}
			continue
		}
		for _, result := range invocation.Results {
			fact := basetypes.DataflowFactFromEdge(result)
			if !fact.HasReturnIndex || fact.ReturnIndex != effect.To.Position {
				continue
			}
			if effect.From.Kind == basetypes.ContentPortExternal {
				if effect.To.Field != "" {
					if err := pass.defineField(ctx, invocation.Call, result.To, effect.To.Field, model); err != nil {
						return err
					}
				}
				continue
			}
			sources, err := pass.effectSources(ctx, invocation, effect.From)
			if err != nil {
				return err
			}
			if err := pass.bindResultSources(ctx, invocation, result, sources, model); err != nil {
				return err
			}
		}
	}
	return nil
}

// transferResult binds the declared input to one covered result, excluding lengths and errors.
func (pass *materializer) transferResult(ctx context.Context, invocation Invocation, result *basetypes.Edge, position int, model *basetypes.ContentModel) error {
	return pass.bindResultSources(ctx, invocation, result, contentSources(invocation, basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: position}), model)
}

// bindResultSources connects actual content inputs without manufacturing receiver or argument identities.
func (pass *materializer) bindResultSources(ctx context.Context, invocation Invocation, result *basetypes.Edge, sources []string, model *basetypes.ContentModel) error {
	for _, source := range sources {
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
		edge.Kind, edge.From, edge.Origin = basetypes.EdgeValueFlow, source, basetypes.OriginASTInferred
		edge.Meta = modelMetadata(edge.Meta, model)
		if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
	}
	return nil
}

// validValues delegates the authoritative scope boundary supplied by the caller.
func (pass *materializer) validValues(ctx context.Context, owner, from, to string) (bool, error) {
	if pass.policy.ValuesMatchOwner == nil || from == "" || to == "" {
		return false, nil
	}
	return pass.policy.ValuesMatchOwner(ctx, owner, []string{from, to})
}

// coverReturn keeps explicit callable-source bindings but prevents implicit argument-to-result shortcuts.
func (pass *materializer) coverReturn(ctx context.Context, result *basetypes.Edge, model *basetypes.ContentModel) error {
	edge := graphcopy.CloneEdge(result)
	edge.Meta = modelMetadata(edge.Meta, model)
	edge.Meta[basetypes.MetaIndependentReturn] = true
	return pass.graph.AddEdgeContext(ctx, edge)
}

// modelMetadata replaces an operation assumption only after its model has materialized.
func modelMetadata(meta map[string]any, model *basetypes.ContentModel) map[string]any {
	meta = graphcopy.CloneMeta(meta)
	if meta == nil {
		meta = map[string]any{}
	}
	assumption, _ := meta[basetypes.MetaValueAssumption].(string)
	if assumption == basetypes.ValueAssumptionOpaqueField || assumption == basetypes.ValueAssumptionOpaqueCall || assumption == basetypes.ValueAssumptionOpaqueOutput {
		delete(meta, basetypes.MetaValueAssumption)
		delete(meta, basetypes.MetaCandidate)
		meta[basetypes.MetaValueProof] = basetypes.ValueProofVerified
	} else if assumption == "" && meta[basetypes.MetaCandidate] != true && meta[basetypes.MetaValueProof] != basetypes.ValueProofCandidate {
		meta[basetypes.MetaValueProof] = basetypes.ValueProofVerified
	}
	meta[basetypes.MetaContentModel], meta[basetypes.MetaContentModelVersion] = model.ID, model.Version
	if len(basetypes.ValuePossibleObjects(meta)) > 1 {
		meta[basetypes.MetaCandidate] = true
		meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	}
	return meta
}
