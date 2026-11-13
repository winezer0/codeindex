package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestFindCalleesPreservesBindingAlternatives covers the public adapter and native traversal together.
func TestFindCalleesPreservesBindingAlternatives(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction},
	}, []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Line: 10, SourceCol: 2, Origin: basetypes.OriginASTResolved,
			Meta: map[string]any{basetypes.MetaArgIndex: 0}},
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Line: 10, SourceCol: 4, Origin: basetypes.OriginASTResolved,
			Meta: map[string]any{basetypes.MetaArgIndex: 1}},
	}))
	service, err := NewService(graph)
	require.NoError(t, err)
	for _, reverse := range []bool{false, true} {
		request := toolscontract.CallQueryRequest{Symbol: "a", Depth: 1, Limit: 5}
		query := service.FindCallees
		if reverse {
			request.Symbol, query = "b", service.FindCallers
		}
		result, err := query(t.Context(), request)
		require.NoError(t, err)
		require.Len(t, result.Nodes, 1)
		require.Len(t, result.Edges, 2)
	}
}

// TestCallAdapterRejectsInvalidIdentity prevents a private metadata error from becoming false coverage.
func TestCallAdapterRejectsInvalidIdentity(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Meta: map[string]any{"invalid": make(chan int)}}
		_, err := queryResultEdges(graphquery.QueryResult{BoundaryPaths: []graphquery.Path{{Edges: []*basetypes.Edge{nil, edge}}}}, reverse)
		require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	}
}
