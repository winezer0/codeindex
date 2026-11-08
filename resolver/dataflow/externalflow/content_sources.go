package externalflow

import "github.com/winezer0/parser/basetypes"

// modelInputsAvailable leaves fallback active when an actual receiver dependency is missing.
func modelInputsAvailable(invocation Invocation, model *basetypes.ContentModel) bool {
	if !actualResultProjection(invocation, model.ResultProjection) {
		return false
	}
	for _, effect := range model.Effects {
		if effect.From.Kind == basetypes.ContentPortReceiver && len(contentSources(invocation, effect.From)) == 0 {
			return false
		}
	}
	return true
}

// contentSources selects finite actual argument or receiver content for one invocation.
func contentSources(invocation Invocation, port basetypes.ContentPort) []string {
	if port.Kind == basetypes.ContentPortReceiver {
		return basetypes.CallReceiverValues(invocation.Call.Meta)
	}
	var sources []string
	for _, argument := range invocation.Arguments {
		fact := basetypes.DataflowFactFromEdge(argument)
		if fact.HasArgIndex && (port.AllArguments || fact.ArgIndex == port.Position) {
			sources = append(sources, argument.From)
		}
	}
	return sources
}

// outputMetadata keeps an unresolved written interval candidate while preserving exact model identity.
func outputMetadata(meta map[string]any, model *basetypes.ContentModel, effect basetypes.ContentEffect) map[string]any {
	meta = modelMetadata(meta, model)
	if effect.Extent != "" {
		meta[basetypes.MetaContentExtent] = effect.Extent
		if effect.LengthReturn != nil {
			meta[basetypes.MetaContentLengthReturn] = *effect.LengthReturn
		}
		meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionPartialContent
		meta[basetypes.MetaCandidate] = true
		meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	}
	return meta
}
