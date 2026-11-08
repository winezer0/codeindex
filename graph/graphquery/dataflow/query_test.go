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

// TestOutEdgesBudgetCountsOnlyOutgoingFlow prevents incoming context from hiding actual outgoing evidence.
func TestOutEdgesBudgetCountsOnlyOutgoingFlow(t *testing.T) {
	reader := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "caller"}, {ID: "source"}, {ID: "sink"}}
	edges := []*basetypes.Edge{
		{From: "caller", To: "source", Kind: basetypes.EdgeValueFlow, Line: 1},
		{From: "caller", To: "source", Kind: basetypes.EdgeValueFlow, Line: 2},
		{From: "caller", To: "source", Kind: basetypes.EdgeValueFlow, Line: 3},
		{From: "source", To: "sink", Kind: basetypes.EdgeValueFlow},
		{From: "source", To: "sink", Kind: basetypes.EdgeArgOf},
		{From: "source", To: "sink", Kind: basetypes.EdgeReturnsTo},
		{From: "source", To: "sink", Kind: basetypes.EdgeReads},
		{From: "source", To: "sink", Kind: basetypes.EdgeReturns},
		{From: "source", To: "sink", Kind: basetypes.EdgeCalls},
	}
	require.NoError(t, reader.AddBatchContext(t.Context(), nodes, edges))
	for _, tc := range []struct {
		name      string
		limit     int
		want      []basetypes.EdgeKind
		truncated bool
	}{
		{"one", 1, []basetypes.EdgeKind{basetypes.EdgeValueFlow}, true},
		{"three", 3, []basetypes.EdgeKind{basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo}, true},
		{"complete", 5, []basetypes.EdgeKind{basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeReads, basetypes.EdgeReturns}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := dataflow.OutEdges(t.Context(), reader, "source", querypolicy.Budget{MaxEdges: tc.limit})
			require.NoError(t, err)
			require.Equal(t, tc.want, edgeKinds(result.Edges))
			require.Equal(t, tc.truncated, result.Truncation.Truncated)
			require.Equal(t, 6, result.Truncation.ScannedEdges)
		})
	}
}

// TestOutEdgesIncomingContextCannotProveAbsence covers a complete-empty false negative at an exact context limit.
func TestOutEdgesIncomingContextCannotProveAbsence(t *testing.T) {
	reader := graph_memory.New()
	flow := &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeValueFlow}
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "caller"}, {ID: "source"}, {ID: "sink"}}, []*basetypes.Edge{
		{From: "caller", To: "source", Kind: basetypes.EdgeValueFlow}, flow,
	}))
	result, err := dataflow.OutEdges(t.Context(), reader, "source", querypolicy.Budget{MaxEdges: 1})
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Edge{flow}, result.Edges)
	require.False(t, result.Truncation.Truncated)
	require.Equal(t, 1, result.Truncation.ScannedEdges)
}

// edgeKinds returns edge kinds in result order.
func edgeKinds(edges []*basetypes.Edge) []basetypes.EdgeKind {
	result := make([]basetypes.EdgeKind, 0, len(edges))
	for _, edge := range edges {
		result = append(result, edge.Kind)
	}
	return result
}
