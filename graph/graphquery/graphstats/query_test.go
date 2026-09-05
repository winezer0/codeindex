package graphstats_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/graphstats"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestQuery verifies native quality, dimension, and health metrics.
func TestQuery(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "a", Kind: basetypes.KindFunction, PkgName: "one", FilePath: "a.go"},
		{ID: "b", Kind: basetypes.KindFunction, PkgName: "two", FilePath: "b.go"},
		{ID: "c", Kind: basetypes.KindVariable, PkgName: "two", FilePath: "b.go"},
	}
	edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := graphstats.Query(ctx, reader, graphstats.Filter{})
	require.NoError(t, err)
	require.Equal(t, map[string]int{"calls": 1}, result.EdgeKinds)
	require.Equal(t, 1, result.ResolvedEdgeCount)
	require.Equal(t, 1, result.CrossPackageEdgeCount)
	require.Equal(t, 1, result.IsolatedNodeCount)
	require.Equal(t, map[string]int{"one": 1, "two": 2}, result.TopPackages)
}

// TestQueryReportsBudgetTruncation verifies shared node and edge limits.
func TestQueryReportsBudgetTruncation(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(ctx, []*basetypes.Node{{ID: "a"}, {ID: "b"}}, []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls},
		{From: "a", To: "b", Kind: basetypes.EdgeReads},
	}))
	result, err := graphstats.Query(ctx, reader, graphstats.Filter{Budget: querypolicy.Budget{MaxNodes: 1, MaxEdges: 1}})
	require.NoError(t, err)
	require.Equal(t, []string{graphquery.TruncationMaxNodes, graphquery.TruncationMaxEdges}, result.Truncation.Reasons)
	require.Equal(t, 2, result.Truncation.ScannedNodes)
	require.Equal(t, 2, result.Truncation.ScannedEdges)
}

// TestQueryDoesNotTruncateAtExactBudget verifies limits are not treated as overflow.
func TestQueryDoesNotTruncateAtExactBudget(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	require.NoError(t, reader.AddBatchContext(ctx, []*basetypes.Node{{ID: "a"}, {ID: "b"}}, []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}}))
	result, err := graphstats.Query(ctx, reader, graphstats.Filter{Budget: querypolicy.Budget{MaxNodes: 2, MaxEdges: 1}})
	require.NoError(t, err)
	require.False(t, result.Truncation.Truncated)
	require.Empty(t, result.Truncation.Reasons)
}
