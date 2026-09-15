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
	edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, ResolutionEvidence: basetypes.EvidenceSystemCatalog}}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, edges))
	result, err := graphstats.Query(ctx, reader, graphstats.Filter{})
	require.NoError(t, err)
	require.Equal(t, map[string]int{"calls": 1}, result.EdgeKinds)
	require.Equal(t, 1, result.ResolvedEdgeCount)
	require.Equal(t, 0, result.UnresolvedEdgeCount)
	require.Equal(t, 1, result.EdgeQualityTotal)
	require.Equal(t, 1, result.CallEdgeTotal)
	require.Equal(t, 1, result.ResolvedCallEdgeCount)
	require.Equal(t, 1, result.ExactCatalogResolvedCount)
	require.Equal(t, 0, result.CallableFallbackResolvedCount)
	require.True(t, result.EdgeQualityExact)
	require.Equal(t, 1, result.IsolatedNodeCount)
	require.Equal(t, map[string]int{"one": 1, "two": 2}, result.TopPackages)
	require.Equal(t, map[string]int{graphstats.ResolutionSourceExactCatalog: 1}, result.EdgeResolutionSources)
}

// TestQueryReportsCallableFallbackSource verifies explicit fallback provenance wins over generic evidence.
func TestQueryReportsCallableFallbackSource(t *testing.T) {
	reader := graph_memory.New()
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, ResolutionEvidence: basetypes.EvidenceSystemCatalog, Meta: map[string]any{basetypes.MetaCallableFallback: true}}
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a"}, {ID: "b"}}, []*basetypes.Edge{edge}))
	result, err := graphstats.Query(t.Context(), reader, graphstats.Filter{})
	require.NoError(t, err)
	require.Equal(t, map[string]int{graphstats.ResolutionSourceCallableFallback: 1}, result.EdgeResolutionSources)
	require.Equal(t, 1, result.CallableFallbackResolvedCount)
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
	require.True(t, result.EdgeQualityExact)
	require.Equal(t, 2, result.EdgeQualityTotal)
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
