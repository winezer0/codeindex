package callpath

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestEnhancePreservesUnresolvedBoundaryEvidence(t *testing.T) {
	edge := &basetypes.Edge{From: "source", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "external", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred, SourceFile: "main.go", Line: 5, SourceCol: 17}
	input := graphquery.QueryResult{BoundaryPaths: []graphquery.Path{{Nodes: []string{"source", edge.To}, Edges: []*basetypes.Edge{edge}}}, Stats: graphquery.QueryStats{VisitedStates: 3, TraversedEdges: 2}}
	input.Truncated = true
	result := Enhance(input, "sink", querypolicy.Policy{IncludeEvidenceEdges: true})
	require.Len(t, result.PotentialPaths, 1)
	require.Len(t, result.Gaps, 1)
	require.Same(t, edge, result.Gaps[0].EvidenceEdges[0])
	require.Equal(t, EdgeRef{From: "source", To: edge.To, Kind: basetypes.EdgeCalls, FilePath: "main.go", Line: 5, SourceCol: 17}, result.PotentialPaths[0].BoundaryRef)
	require.Equal(t, input.Stats, result.Stats)
	require.Equal(t, input.Truncation, result.Truncation)
}

// TestEnhancePreservesCompletePathsAndGaps keeps source evidence and incompleteness independent.
func TestEnhancePreservesCompletePathsAndGaps(t *testing.T) {
	edge := &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 23, Alias: "invoke", ArgCount: basetypes.ArityPtr(basetypes.ExactArity(2))}
	input := graphquery.QueryResult{Paths: []graphquery.Path{{Nodes: []string{"source", "sink"}, Edges: []*basetypes.Edge{edge}}},
		Gaps: []graphquery.QueryGap{{Code: "max_depth", From: "source", To: "sink", Kind: basetypes.EdgeCalls, Truncated: true, LowerBound: 2}}}
	result := Enhance(input, "sink", querypolicy.Policy{})
	require.Equal(t, input.Paths[0].Nodes, result.Paths[0].Nodes)
	require.Same(t, edge, result.Paths[0].Edges[0])
	require.Equal(t, 1, *result.LowerBound)
	wantBound := 2
	require.Equal(t, []CallPathGap{{Code: "max_depth", From: "source", To: "sink", BreakpointNodeID: "source", TargetNodeID: "sink", Kind: basetypes.EdgeCalls, Truncated: true, LowerBound: &wantBound}}, result.Gaps)
	require.Equal(t, EdgeRef{From: "source", To: "sink", Kind: basetypes.EdgeCalls, FilePath: "main.go", Line: 5, SourceCol: 23, Alias: "invoke", ArgCount: "2"}, edgeRefOf(edge))
	require.Equal(t, EdgeRef{}, edgeRefOf(nil))
	result.Paths[0].Nodes[0] = "changed"
	require.Equal(t, "source", input.Paths[0].Nodes[0])
}
