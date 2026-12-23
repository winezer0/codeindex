package toolscontract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
)

// TestChainFromPathPreservesEvidence validates original identities and missing-coordinate behavior.
func TestChainFromPathPreservesEvidence(t *testing.T) {
	path := GraphPath{NodeIDs: []string{"a", "b"}, Edges: []EdgeInfo{{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12, SourceCol: 3}}}
	chain, err := ChainFromPath(path)
	require.NoError(t, err)
	require.NotEmpty(t, chainfuncsflow.ExactKey(chain))
	require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 12, Column: 3}, chain.Nodes[1].Position)
	require.Empty(t, chain.Nodes[0].Owner.ID)
	path.Edges[0].SourceCol = 0
	chain, err = ChainFromPath(path)
	require.NoError(t, err)
	require.Empty(t, chainfuncsflow.ExactKey(chain))
	path.Truncated = true
	chain, err = ChainFromPath(path)
	require.NoError(t, err)
	require.Equal(t, chainfuncsflow.Chain{}, chain)
	path.Edges[0].To = "broken"
	_, err = ChainFromPath(path)
	require.Error(t, err)
}

// TestChainPositionsRespectDirection refuses transient reverse paths and unknown directions.
func TestChainPositionsRespectDirection(t *testing.T) {
	for _, test := range []struct {
		direction FlowDirection
		want      bool
	}{
		{"", true}, {FlowDirectionForward, true}, {FlowDirectionReverse, false}, {"unknown", false},
	} {
		edge := EdgeInfo{Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, SourceCol: 1, TraversalDirection: test.direction}
		require.Equal(t, test.want, edge.HasChainPosition())
	}
	require.False(t, (EdgeInfo{Kind: basetypes.EdgeRouteToHandler}).HasChainPosition())
}
