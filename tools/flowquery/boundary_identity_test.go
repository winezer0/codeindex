package flowquery

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestBoundaryIdentityPreservesFullProof separates same-line calls and distinct prefixes.
func TestBoundaryIdentityPreservesFullProof(t *testing.T) {
	service := &Service{store: graph_memory.New()}
	for _, change := range []string{"boundary_column", "prefix_column", "binding"} {
		t.Run(change, func(t *testing.T) {
			prefix := &basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls,
				SourceFile: "main.go", Line: 4, SourceCol: 3}
			boundary := &basetypes.Edge{From: "middle", To: basetypes.ToNode{Name: "missing", NodeKind: basetypes.KindFunction, IsResolved: false}.ToNodeID(),
				Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 8, SourceCol: 7}
			otherPrefix, otherBoundary := *prefix, *boundary
			switch change {
			case "boundary_column":
				otherBoundary.SourceCol = 24
			case "prefix_column":
				otherPrefix.SourceCol = 15
			case "binding":
				otherBoundary.Meta = map[string]any{basetypes.MetaOccurrenceID: "another-call"}
			}
			paths := []flowresult.PotentialPath{
				{PrefixNodes: []string{"source", "middle"}, PrefixEdges: []*basetypes.Edge{prefix}, BoundaryEdge: boundary},
				{PrefixNodes: []string{"source", "middle"}, PrefixEdges: []*basetypes.Edge{&otherPrefix}, BoundaryEdge: &otherBoundary},
			}
			input := projectionInput{Request: toolscontract.FlowPathRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall}},
				Traced: flowresult.Result{PotentialPaths: paths}}
			result, err := service.project(t.Context(), input)
			require.NoError(t, err)
			require.Len(t, result.PotentialPaths, 2)
			require.NotEqual(t, result.PotentialPaths[0].ID, result.PotentialPaths[1].ID)
			require.Equal(t, 7, result.PotentialPaths[0].BoundaryRef.SourceCol)
			again, err := service.project(t.Context(), input)
			require.NoError(t, err)
			require.Equal(t, result, again)
			require.Equal(t, 7, boundary.SourceCol)
		})
	}
}
