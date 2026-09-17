package flowresult

import (
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// EffectiveEdgeConfidence returns the profile-neutral origin confidence.
func EffectiveEdgeConfidence(edge *basetypes.Edge) float64 {
	if edge == nil {
		return 0
	}
	return basetypes.OriginScore(edge.Origin)
}

// BoundaryConfidence limits unresolved boundaries to neutral confidence.
func BoundaryConfidence(edge *basetypes.Edge) float64 {
	confidence := EffectiveEdgeConfidence(edge)
	neutral := basetypes.OriginScore("")
	if confidence > neutral {
		return neutral
	}
	return confidence
}

func candidateIDs(edge *basetypes.Edge) []string {
	return traverse.CandidateNodeIDsFromEdge(edge)
}

func candidateEvidence(edge *basetypes.Edge) []basetypes.CandidateEvidence {
	return traverse.CandidateEvidenceFromEdge(edge)
}

func edgeMetaString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, _ := edge.Meta[key].(string)
	return value
}
