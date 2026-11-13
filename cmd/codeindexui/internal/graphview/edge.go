package graphview

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// Edge is the WebUI projection of a graph edge with query-derived confidence.
type Edge struct {
	Relation
	Confidence       float64 `json:"confidence"`
	ConfidenceSource string  `json:"confidence_source"`
}

// NativeEdge keeps native evidence and makes zero display confidence explicit.
type NativeEdge struct {
	toolscontract.EdgeInfo
	Confidence float64 `json:"confidence"`
	FilePath   string  `json:"file_path,omitempty"`
	State      string  `json:"state,omitempty"`
}

// NativeEdges exposes native confidence without reconstructing legacy graph DTOs.
func NativeEdges(edges []toolscontract.EdgeInfo) []NativeEdge {
	result := make([]NativeEdge, 0, len(edges))
	for _, edge := range edges {
		result = append(result, NativeEdge{EdgeInfo: edge, Confidence: edge.Confidence, FilePath: edge.SourceFile, State: edge.ResolutionState})
	}
	return result
}

// ProjectEdge derives display confidence without mutating the graph model.
func ProjectEdge(edge *Relation) *Edge {
	if edge == nil {
		return nil
	}
	return &Edge{
		Relation:         *edge,
		Confidence:       basetypes.OriginScore(edge.Origin),
		ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy,
	}
}

// ProjectEdges projects graph edges for WebUI responses.
func ProjectEdges(edges []*Relation) []*Edge {
	result := make([]*Edge, 0, len(edges))
	for _, edge := range edges {
		result = append(result, ProjectEdge(edge))
	}
	return result
}
