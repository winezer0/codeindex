package dataflow_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/dataflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestOutEdges verifies canonical and compatibility data-flow selection.
func TestOutEdges(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindVariable}, {ID: "c", Kind: basetypes.KindVariable}}
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeValueFlow},
		{From: "a", To: "c", Kind: basetypes.EdgeReads},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls},
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := dataflow.OutEdges(ctx, reader, "a", querypolicy.Budget{MaxEdges: 10})
	require.NoError(t, err)
	require.Equal(t, []basetypes.EdgeKind{basetypes.EdgeValueFlow, basetypes.EdgeReads}, edgeKinds(result.Edges))
}

// TestOutEdgesRejectsInvalidInput verifies the public reader contract.
func TestOutEdgesRejectsInvalidInput(t *testing.T) {
	_, err := dataflow.OutEdges(nil, graph_memory.New(), "a", querypolicy.Budget{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = dataflow.OutEdges(context.Background(), nil, "a", querypolicy.Budget{})
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
}

// TestOutEdgesReportsBudgetTruncation verifies common edge-budget diagnostics.
func TestOutEdgesReportsBudgetTruncation(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(ctx, []*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}, []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeReads}, {From: "a", To: "c", Kind: basetypes.EdgeReturns},
	}))
	result, err := dataflow.OutEdges(ctx, reader, "a", querypolicy.Budget{MaxEdges: 1})
	require.NoError(t, err)
	require.Len(t, result.Edges, 1)
	require.Equal(t, []string{graphquery.TruncationMaxEdges}, result.Truncation.Reasons)
}

// edgeKinds returns edge kinds in result order.
func edgeKinds(edges []*basetypes.Edge) []basetypes.EdgeKind {
	result := make([]basetypes.EdgeKind, 0, len(edges))
	for _, edge := range edges {
		result = append(result, edge.Kind)
	}
	return result
}
