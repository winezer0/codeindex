package graphstats

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestEdgeQuality verifies persisted, candidate, unresolved, and virtual classifications.
func TestEdgeQuality(t *testing.T) {
	virtual := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Origin: basetypes.OriginASTResolved},
		{From: "a", To: virtual, Meta: map[string]any{basetypes.MetaCandidateCount: 2}},
		{From: "a", To: virtual}, nil,
	}
	resolved, candidate, unresolved, virtualCount, total := edgeQuality(edges)
	require.Equal(t, []int{1, 1, 1, 1, 3}, []int{resolved, candidate, unresolved, virtualCount, total})
	require.Equal(t, string(querypolicy.StateUnresolved), edgeState(nil))
}

// TestDimensions verifies deterministic top dimensions and metadata helpers.
func TestDimensions(t *testing.T) {
	nodes := make([]*basetypes.Node, 0, 13)
	for index := 0; index < 13; index++ {
		nodes = append(nodes, &basetypes.Node{ID: fmt.Sprint(index), PkgName: fmt.Sprint(index)})
	}
	top, count := topNodes(nodes, func(node *basetypes.Node) string { return node.PkgName })
	require.Len(t, top, 12)
	require.Equal(t, 13, count)
	require.Nil(t, optional(""))
	require.Equal(t, []string{"x"}, optional("x"))
	require.Equal(t, basetypes.OriginUnknown, display(""))
	require.Equal(t, "x", display("x"))
	require.Equal(t, 3, candidateCount(&basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateCount: int64(3)}}))
	require.Equal(t, 4, candidateCount(&basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateCount: float64(4)}}))
}
