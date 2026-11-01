package flowresult

import (
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

func TestNormalizePreservesGapBoundaryAndScope(t *testing.T) {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeWrites}
	result := Normalize(graphquery.QueryResult{Gaps: []graphquery.QueryGap{{Code: analysiscontract.GapAccessValueFlowUnproven, From: "a", BoundaryEdge: edge}, {Code: "bounded", Scope: analysiscontract.GapScopeQuery, Truncated: true}}}, false)
	if len(result.Gaps) != 2 || result.Gaps[0].Scope != analysiscontract.GapScopeRoot || result.Gaps[0].BoundaryEdge != edge || result.Gaps[1].Scope != analysiscontract.GapScopeQuery {
		t.Fatalf("gap evidence lost: %+v", result.Gaps)
	}
}

func TestNormalizeSeparatesConfirmedAndUnresolvedBoundaryPaths(t *testing.T) {
	confirmedEdge := &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}
	unresolvedID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "sink", IsResolved: false}.ToNodeID()
	unresolvedEdge := &basetypes.Edge{From: "source", To: unresolvedID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	result := Normalize(graphquery.QueryResult{Paths: []graphquery.Path{
		{Nodes: []string{"source", "sink"}, Edges: []*basetypes.Edge{confirmedEdge}},
		{Nodes: []string{"source", unresolvedID}, Edges: []*basetypes.Edge{unresolvedEdge}},
	}}, true)

	if len(result.Paths) != 1 || len(result.PotentialPaths) != 1 || len(result.Gaps) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Gaps[0].EvidenceEdges) != 1 || result.Gaps[0].BoundaryEdge != unresolvedEdge {
		t.Fatalf("gap = %+v, want retained boundary evidence", result.Gaps[0])
	}
	if result.LowerBound == nil || *result.LowerBound != 1 {
		t.Fatalf("lower bound = %v, want 1", result.LowerBound)
	}
}

func TestNormalizeDoesNotAliasPathSlices(t *testing.T) {
	nodes := []string{"source", "sink"}
	edges := []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}}
	result := Normalize(graphquery.QueryResult{Paths: []graphquery.Path{{Nodes: nodes, Edges: edges}}}, false)
	nodes[0] = "changed"
	edges[0] = nil
	if result.Paths[0].Nodes[0] != "source" || result.Paths[0].Edges[0] == nil {
		t.Fatalf("normalized path aliases input slices: %+v", result.Paths[0])
	}
}
