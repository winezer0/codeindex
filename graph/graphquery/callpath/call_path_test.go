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

// TestEnhanceUnknownBoundaryKeepsEvidenceOptional verifies unknown columns and reasons remain explicit.
func TestEnhanceUnknownBoundaryKeepsEvidenceOptional(t *testing.T) {
	edge := &basetypes.Edge{From: "caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "call.go", Line: 8, Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{basetypes.MetaResolverReason: "ambiguous_target"}}
	input := graphquery.QueryResult{Paths: []graphquery.Path{{Nodes: []string{"caller", edge.To}, Edges: []*basetypes.Edge{edge}}},
		Gaps: []graphquery.QueryGap{{Code: "unknown", From: "caller", Kind: basetypes.EdgeCalls}}}
	result := Enhance(input, "target", querypolicy.Policy{})
	require.Empty(t, result.Paths)
	require.Nil(t, result.LowerBound)
	require.Equal(t, "ambiguous_target", result.PotentialPaths[0].ResolverReason)
	require.Zero(t, result.PotentialPaths[0].BoundaryRef.SourceCol)
	require.Nil(t, result.Gaps[0].EvidenceEdges)
	require.Nil(t, result.Gaps[1].LowerBound)
	require.Equal(t, "target", result.Gaps[1].TargetNodeID)
	require.Empty(t, resolverReason(nil))
	require.Empty(t, resolverReason(&basetypes.Edge{}))
	require.False(t, pathEndsAtUnresolved(graphquery.Path{}))
	require.False(t, pathEndsAtUnresolved(graphquery.Path{Edges: []*basetypes.Edge{nil}}))
}

// TestCallConfidenceRetainsBoundaryCeiling verifies scores never promote unresolved proof.
func TestCallConfidenceRetainsBoundaryCeiling(t *testing.T) {
	resolved := &basetypes.Edge{Origin: basetypes.OriginASTResolved}
	fallback := &basetypes.Edge{Origin: basetypes.OriginASTInferredFallback}
	for _, test := range []struct {
		name  string
		edges []*basetypes.Edge
		want  float64
	}{
		{"empty", nil, 1},
		{"missing", []*basetypes.Edge{resolved, nil}, 0},
		{"weakest", []*basetypes.Edge{resolved, fallback}, basetypes.OriginScore(fallback.Origin)},
	} {
		t.Run(test.name, func(t *testing.T) { require.Equal(t, test.want, callPathConfidence(test.edges)) })
	}
	require.Zero(t, EffectiveCallEdgeConfidence(nil))
	require.Equal(t, basetypes.OriginScore(""), callPathBoundaryConfidence(resolved))
	require.Equal(t, basetypes.OriginScore(""), CallPathBoundaryConfidence(fallback))
	require.Zero(t, CallPathBoundaryConfidence(nil))
	require.Equal(t, basetypes.OriginASTResolved, resolved.Origin)
}
