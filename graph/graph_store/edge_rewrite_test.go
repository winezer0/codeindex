package graph_store_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestRewriteEdgeTargetUpdatesIndexes 验证统一重写同时清理旧入边并建立新入边。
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

// TestRetargetEdgeNoOp 验证空目标与相同目标不会产生重索引任务。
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
