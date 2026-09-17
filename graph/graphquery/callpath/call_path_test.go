package callpath

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestEnhancePreservesUnresolvedBoundaryEvidence(t *testing.T) {
	edge := &basetypes.Edge{From: "source", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "external", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}
	result := Enhance(graphquery.QueryResult{BoundaryPaths: []graphquery.Path{{Nodes: []string{"source", edge.To}, Edges: []*basetypes.Edge{edge}}}}, "sink", querypolicy.Policy{IncludeEvidenceEdges: true})
	require.Len(t, result.PotentialPaths, 1)
	require.Len(t, result.Gaps, 1)
	require.Same(t, edge, result.Gaps[0].EvidenceEdges[0])
}
