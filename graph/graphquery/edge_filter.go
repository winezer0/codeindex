package graphquery

import (
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

const (
	diagnosticStates    = "state_budget"
	diagnosticFanout    = "fanout_budget"
	diagnosticCancelled = "cancelled"
)

func filterOptions(policy Policy) FilterOptions {
	return FilterOptions{
		AllowedKinds:       policy.AllowedKinds,
		AllowedFamilies:    policy.AllowedFamilies,
		IncludeSpeculative: policy.IncludeSpeculative,
		MinConfidence:      policy.MinConfidence,
		MinTier:            policy.MinTier,
	}
}

func policyDiagnostics(policy Policy) []QueryDiagnostic {
	diagnostics := ValidateOptions(filterOptions(policy))
	result := make([]QueryDiagnostic, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		result = append(result, QueryDiagnostic{
			Code: diagnostic.Code, Message: diagnostic.Message,
			Family: diagnostic.Family, Count: diagnostic.Count,
		})
	}
	return result
}

func relationContext(edge *basetypes.Edge) RelationContext {
	if edge == nil {
		return RelationContext{}
	}
	context := RelationContext{
		AtomicKind:    edge.Kind,
		Family:        basetypes.EdgeKindFamily(edge.Kind),
		Origin:        edge.Origin,
		Confidence:    edge.Confidence,
		Vias:          append([]string(nil), edge.Vias...),
		SourceFile:    edge.SourceFile,
		Line:          edge.Line,
		IsUnresolved:  repoutils.IsUnresolvedTarget(edge.To),
		IsSpeculative: Evaluate(edge, FilterOptions{}).Reason == ReasonSpeculative,
	}
	if context.Confidence == 0 {
		context.Confidence = basetypes.EdgeTierScore(edge.Origin, edge.Kind)
	}
	if value, ok := edge.Meta[basetypes.MetaDerivedFrom].(basetypes.EdgeKind); ok {
		context.ProjectionSource = value
	} else if value, ok := edge.Meta[basetypes.MetaDerivedFrom].(string); ok {
		context.ProjectionSource = basetypes.EdgeKind(value)
	}
	return context
}
