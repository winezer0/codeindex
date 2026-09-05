package traverse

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
		AllowedKinds:    policy.AllowedKinds,
		AllowedFamilies: policy.AllowedFamilies,
		AllowedLayers:   policy.AllowedLayers,
		Confidence:      policy.Confidence,
	}
}
func policyDiagnostics(policy Policy) []QueryDiagnostic {
	diagnostics := ValidateOptions(filterOptions(policy))
	result := make([]QueryDiagnostic, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		result = append(result, QueryDiagnostic{
			Code: diagnostic.Code, Message: diagnostic.Message,
			Family: diagnostic.Family, Layer: diagnostic.Layer, Count: diagnostic.Count,
		})
	}
	return result
}
func relationContext(edge *basetypes.Edge) RelationContext {
	if edge == nil {
		return RelationContext{}
	}
	descriptor, _ := basetypes.DescribeRelation(edge.Kind)
	context := RelationContext{
		Relation:          descriptor,
		Origin:            edge.Origin,
		Confidence:        basetypes.OriginScore(edge.Origin),
		SemanticSource:    metadataString(edge, basetypes.MetaSemanticSource),
		ResolverReason:    metadataString(edge, basetypes.MetaResolverReason),
		CandidateNodeIDs:  ExplicitCandidateNodeIDsFromEdge(edge),
		CandidateEvidence: CandidateEvidenceFromEdge(edge),
		ResolutionState:   ResolutionStateOf(edge),
		Vias:              append([]string(nil), edge.Vias...),
		SourceFile:        edge.SourceFile,
		Line:              edge.Line,
		IsUnresolved:      repoutils.IsUnresolvedTarget(edge.To),
		IsSpeculative:     edge.Origin == basetypes.OriginSpeculative,
	}
	if value, ok := edge.Meta[basetypes.MetaDerivedFrom].(basetypes.EdgeKind); ok {
		context.ProjectionSource = value
	} else if value, ok := edge.Meta[basetypes.MetaDerivedFrom].(string); ok {
		context.ProjectionSource = basetypes.EdgeKind(value)
	}
	return context
}

// RelationContextOf returns auditable query-time context for one edge.
func RelationContextOf(edge *basetypes.Edge) RelationContext {
	return relationContext(edge)
}

// metadataString returns a string metadata value without exposing malformed metadata.
func metadataString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, ok := edge.Meta[key].(string)
	if !ok {
		return ""
	}
	return value
}
