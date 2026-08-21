package graphquery

import "github.com/winezer0/parser/basetypes"

// EffectiveCallEdgeConfidence returns the persisted edge confidence, falling
// back to the shared origin/kind score when the edge has no explicit score.
func EffectiveCallEdgeConfidence(edge *basetypes.Edge) float64 {
	if edge == nil {
		return 0
	}
	if edge.Confidence > 0 {
		return edge.Confidence
	}
	return basetypes.EdgeTierScore(edge.Origin, edge.Kind)
}

// CallPathBoundaryConfidence applies the existing neutral edge score as a
// ceiling when a path reaches an unresolved target. The persisted edge is not
// changed; this is only query-result confidence degradation.
func CallPathBoundaryConfidence(edge *basetypes.Edge) float64 {
	confidence := EffectiveCallEdgeConfidence(edge)
	neutral := basetypes.EdgeTierScore("", basetypes.EdgeCalls)
	if confidence > neutral {
		return neutral
	}
	return confidence
}

func callPathEdgeConfidence(edge *basetypes.Edge) float64 {
	return EffectiveCallEdgeConfidence(edge)
}

func callPathBoundaryConfidence(edge *basetypes.Edge) float64 {
	return CallPathBoundaryConfidence(edge)
}

func callPathConfidence(edges []*basetypes.Edge) float64 {
	if len(edges) == 0 {
		return 1
	}
	confidence := 1.0
	for _, edge := range edges {
		if edge == nil {
			return 0
		}
		if score := callPathEdgeConfidence(edge); score < confidence {
			confidence = score
		}
	}
	return confidence
}
