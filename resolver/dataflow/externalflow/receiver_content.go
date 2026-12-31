package externalflow

import (
	"context"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// retainReceiverContent carries actual pre-use mutation inputs through declared receiver-to-return ports.
// Parser-local state cannot see a reference returned by another source file.
func (pass *materializer) retainReceiverContent(ctx context.Context, invocation Invocation, model *basetypes.ContentModel) error {
	if len(invocation.Results) == 0 {
		return nil
	}
	var slots []int
	for _, effect := range model.Effects {
		if effect.From.Kind == basetypes.ContentPortReceiver && effect.From.Field == "" && effect.To.Kind == basetypes.ContentPortReturn && effect.To.Field == "" {
			slots = append(slots, effect.To.Position)
		}
	}
	if len(slots) == 0 {
		return nil
	}
	var sources []string
	for _, receiver := range basetypes.CallReceiverValues(invocation.Call.Meta) {
		mutations, err := pass.receiverContentMutations(ctx, invocation.Call, receiver)
		if err != nil {
			return err
		}
		for _, mutation := range mutations {
			sources = append(sources, mutation.sources...)
		}
	}
	sources = uniqueReceiverValues(sources)
	if len(sources) == 0 {
		return nil
	}
	for _, result := range invocation.Results {
		fact := basetypes.DataflowFactFromEdge(result)
		if !fact.HasReturnIndex || !containsSlot(slots, fact.ReturnIndex) {
			continue
		}
		candidate := graphcopy.CloneEdge(result)
		if candidate.Meta == nil {
			candidate.Meta = map[string]any{}
		}
		delete(candidate.Meta, basetypes.MetaValueAssumption)
		delete(candidate.Meta, basetypes.MetaIndependentReturn)
		candidate.Meta[basetypes.MetaCandidate] = true
		candidate.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
		if err := pass.bindResultSources(ctx, invocation, candidate, sources, model); err != nil {
			return err
		}
	}
	return nil
}

// receiverContentMutations shares invocation matching with configuration state and excludes known later calls.
func (pass *materializer) receiverContentMutations(ctx context.Context, use *basetypes.Edge, receiver string) ([]receiverStateMutation, error) {
	mutations, err := pass.receiverMutationsAcrossOwners(ctx, use, receiver, pass.receiverMutationContentSources)
	if err != nil {
		return nil, err
	}
	for _, candidate := range pass.stateReceiverOwners[use.From] {
		if candidate.Call == use || candidate.Call.SourceFile != use.SourceFile || !receiverExecutionCanAffectUse(receiverExecutionSite{call: candidate.Call}, use) {
			continue
		}
		same, err := pass.receiverInvocationMatchesObject(ctx, use, candidate, receiver)
		if err != nil {
			return nil, err
		}
		if !same {
			continue
		}
		sources, err := pass.receiverMutationContentSources(ctx, candidate)
		if err != nil {
			return nil, err
		}
		mutations = append(mutations, receiverStateMutation{invocation: candidate, sources: sources})
	}
	return mutations, nil
}

// receiverInvocationMatchesObject checks each actual receiver without using its textual name.
func (pass *materializer) receiverInvocationMatchesObject(ctx context.Context, use *basetypes.Edge, invocation Invocation, object string) (bool, error) {
	for _, value := range basetypes.CallReceiverValues(invocation.Call.Meta) {
		same, err := pass.receiverContextMatchesObject(ctx, use, value, object)
		if err != nil || same {
			return same, err
		}
	}
	return false, nil
}

// receiverMutationContentSources honors declared write ports; selectors do not become content.
// Calls without an executable write contract retain conservative actual-input dependencies.
func (pass *materializer) receiverMutationContentSources(ctx context.Context, invocation Invocation) ([]string, error) {
	invocation = compatibleInvocation(invocation)
	model := modelForInvocation(invocation)
	if model == nil || model.RequiresDefaultReceiver || len(model.RequiredOrigins) != 0 || !supportedModel(model) {
		return invocationSources(invocation), nil
	}
	var sources []string
	declared := false
	for _, effect := range model.Effects {
		if effect.To.Kind != basetypes.ContentPortReceiver || effect.To.Field != basetypes.ContentStorageField {
			continue
		}
		declared = true
		values, err := pass.effectSources(ctx, invocation, effect.From)
		if err != nil {
			return nil, err
		}
		sources = append(sources, values...)
	}
	if !declared {
		return invocationSources(invocation), nil
	}
	return uniqueReceiverValues(sources), nil
}
