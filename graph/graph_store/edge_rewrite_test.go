package graph_store_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestRewriteEdgeTargetUpdatesIndexes verifies that unified rewriting cleans old in-edges and establishes new in-edges simultaneously.
func TestRewriteEdgeTargetUpdatesIndexes(t *testing.T) {
	graph := graph_memory.New()
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 2}
	graph.AddEdge(edge)
	require.True(t, graph_store.RewriteEdgeTarget(graph, edge, "new"))
	require.Empty(t, graph.GetInEdges("old"))
	require.Len(t, graph.GetInEdges("new"), 1)
	require.Equal(t, "new", graph.GetOutEdges("caller")[0].To)
	require.NoError(t, graph.VerifyEdgeIdentities())
}

// TestRetargetEdgeNoOp verifies that empty or identical targets produce no reindex task.
func TestRetargetEdgeNoOp(t *testing.T) {
	edge := &basetypes.Edge{From: "caller", To: "same", Kind: basetypes.EdgeCalls}
	tests := []struct {
		name  string
		newTo string
	}{
		{name: "same target", newTo: "same"},
		{name: "empty target", newTo: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, changed := graph_store.RetargetEdge(edge, test.newTo)
			require.False(t, changed)
		})
	}
}
