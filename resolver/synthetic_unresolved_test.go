package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveSyntheticUnresolvedMarksLowConfidence 验证动态兜底边及节点的低可信元数据，入参为测试上下文，返回值为空。
func TestResolveSyntheticUnresolvedMarksLowConfidence(t *testing.T) {
	tests := []struct {
		name     string
		edgeKind basetypes.EdgeKind
		nodeKind basetypes.NodeKind
	}{
		{name: "field read", edgeKind: basetypes.EdgeReads, nodeKind: basetypes.KindField},
		{name: "argument target", edgeKind: basetypes.EdgeArgOf, nodeKind: basetypes.KindFunction},
		{name: "annotation", edgeKind: basetypes.EdgeAnnotated, nodeKind: basetypes.KindType},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := graph_memory.New()
			store.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: "go"})
			edge := &basetypes.Edge{From: "caller", Kind: test.edgeKind}
			resolver := New(store)

			resolved := resolver.resolveSyntheticUnresolved(nil, edge, basetypes.ToNode{}, "dynamicTarget")

			require.True(t, resolved)
			assert.Equal(t, ConfidenceDynamicFallback, edge.Confidence)
			assert.Equal(t, basetypes.OriginASTInferred, edge.Origin)
			assert.Equal(t, true, edge.Meta[basetypes.MetaSynthetic])
			assert.Equal(t, true, edge.Meta[basetypes.MetaSpeculative])
			assert.Equal(t, basetypes.ResolverReasonCrossFileOrDynamic, edge.Meta[basetypes.MetaResolverReason])
			node := requireSyntheticNode(t, store, edge.To)
			assert.Equal(t, test.nodeKind, node.Kind)
			assert.Equal(t, true, node.Meta[basetypes.MetaSpeculative])
			assert.Equal(t, basetypes.ResolverReasonCrossFileOrDynamic, node.Meta[basetypes.MetaResolverReason])
		})
	}
}

func requireSyntheticNode(t *testing.T, store *graph_memory.Graph, id string) *basetypes.Node {
	t.Helper()
	node := store.GetNode(id)
	require.NotNil(t, node)
	return node
}
