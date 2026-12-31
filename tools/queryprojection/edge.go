// Package queryprojection owns detached graph-to-query evidence projections.
package queryprojection

import (
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// EdgeInfoFromEdge preserves canonical edge facts consistently for catalog and flow queries.
func EdgeInfoFromEdge(e *basetypes.Edge) toolscontract.EdgeInfo {
	if e == nil {
		return toolscontract.EdgeInfo{}
	}
	fact := basetypes.DataflowFactFromEdge(e)
	framework, _ := basetypes.FrameworkBindingFromMeta(e.Meta)
	candidate, _ := e.Meta[basetypes.MetaCandidate].(bool)
	result := toolscontract.EdgeInfo{
		Meta:  graphcopy.CloneMeta(e.Meta),
		Alias: e.Alias, CrossRepo: e.CrossRepo,
		TargetModuleClass: e.TargetModuleClass, TargetResolutionState: e.ResolutionState,
		TargetRelation: e.TargetRelation, ResolutionEvidence: e.ResolutionEvidence, CallBoundaryKind: e.CallBoundaryKind,
		Candidate:         candidate,
		CandidateStatus:   metadataString(e, basetypes.MetaCandidateStatus),
		CallReceiverMode:  metadataString(e, basetypes.MetaCallReceiverMode),
		From:              e.From,
		To:                e.To,
		Kind:              e.Kind,
		SourceFile:        e.SourceFile,
		Line:              e.Line,
		SourceCol:         e.SourceCol,
		ArgIndex:          fact.ArgIndex,
		HasArgIndex:       fact.HasArgIndex,
		ReturnPosition:    fact.ReturnIndex,
		HasReturnPosition: fact.HasReturnIndex,
		CallSiteID:        fact.CallSiteID,
		OccurrenceID:      fact.OccurrenceID,
		CallerCallable:    fact.CallerCallable,
		Origin:            e.Origin,
		Vias:              append([]string(nil), e.Vias...),
		Confidence:        flowresult.EffectiveEdgeConfidence(e),
		ConfidenceSource:  toolscontract.ConfidenceSourceOriginPolicy,
		SemanticSource:    metadataString(e, basetypes.MetaSemanticSource),
		ResolverReason:    metadataString(e, basetypes.MetaResolverReason),
		Speculative:       e.Origin == basetypes.OriginSpeculative,
		ResolutionState:   string(traverse.ResolutionStateOf(e)),
		CandidateNodeIDs:  traverse.ExplicitCandidateNodeIDsFromEdge(e),
		CandidateEvidence: traverse.CandidateEvidenceFromEdge(e),
		CandidateCount:    metadataInt(e, basetypes.MetaCandidateCount),
		DynamicMechanism:  metadataString(e, basetypes.MetaDynamicMechanism),
		DynamicExpression: metadataString(e, basetypes.MetaDynamicExpression),
		DynamicKey:        metadataString(e, basetypes.MetaDynKey),
		DynamicKeyKind:    metadataString(e, basetypes.MetaDynamicKeyKind),
		DynamicReceiver:   metadataString(e, basetypes.MetaDynReceiver),
		FactOrigin:        metadataString(e, basetypes.MetaFactOrigin),
		AnalysisRevision:  metadataString(e, basetypes.MetaAnalysisRevision),
	}
	result.UnresolvedTarget = fact.UnresolvedTarget
	result.SetFrameworkBinding(framework)
	return result
}

// metadataString reads a parser-owned scalar without inventing missing facts.
func metadataString(edge *basetypes.Edge, key string) string {
	value, _ := edge.Meta[key].(string)
	return value
}

// metadataInt accepts numeric metadata from memory and decoded persistence.
func metadataInt(edge *basetypes.Edge, key string) int {
	return nodeMetadataInt(edge.Meta[key])
}
