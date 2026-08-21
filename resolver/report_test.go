package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestBuildResolutionReport verifies resolution status, structured external, and confidence tier statistics.
func TestBuildResolutionReport(t *testing.T) {
	graph := graph_memory.New()
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "exact", Kind: basetypes.EdgeCalls, Confidence: ConfidenceExactTarget, Origin: basetypes.OriginASTResolved})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "fallback", Kind: basetypes.EdgeCalls, Confidence: ConfidenceGlobalFallback, Origin: basetypes.OriginTextMatched})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Confidence: ConfidenceSpeculative, Origin: basetypes.OriginASTInferred})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "external", Kind: basetypes.EdgeCalls, Source: basetypes.SourceDep, Confidence: ConfidenceRepositoryFallback})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "module", Kind: basetypes.EdgeImports, Source: basetypes.SourceDep})

	report := mustBuildResolutionReport(t, graph)
	require.Equal(t, 4, report.TotalRelations)
	require.Equal(t, 3, report.ResolvedRelations)
	require.Equal(t, 1, report.UnresolvedRelations)
	require.Equal(t, 1, report.ExternalRelations)
	require.Equal(t, 1, report.LowConfidenceResolved)
	require.Equal(t, 0.75, report.ResolutionRate())
	require.Equal(t, 1, report.ByConfidenceBand[confidenceBandHigh])
	require.Equal(t, 1, report.ByConfidenceBand[confidenceBandMedium])
	require.Equal(t, 2, report.ByConfidenceBand[confidenceBandLow])
	require.Equal(t, 1, report.ByOrigin[basetypes.OriginASTResolved])
	require.Equal(t, 1, report.ByOrigin[basetypes.OriginTextMatched])
}

// TestResolutionReportEmpty verifies that an empty graph report has stable zero values and resolution rate.
func TestResolutionReportEmpty(t *testing.T) {
	report := mustBuildResolutionReport(t, graph_memory.New())
	require.Zero(t, report.TotalRelations)
	require.Equal(t, 1.0, report.ResolutionRate())
	require.Empty(t, report.ByOrigin)
	require.Empty(t, report.ByConfidenceBand)
}

// TestResolutionReportMerge verifies that multi-repository reports merge stably by field and group.
func TestResolutionReportMerge(t *testing.T) {
	report := ResolutionReport{TotalRelations: 1, ResolvedRelations: 1, ByOrigin: map[string]int{"a": 1}}
	report.Merge(ResolutionReport{TotalRelations: 2, UnresolvedRelations: 2, ByOrigin: map[string]int{"b": 2}, ByConfidenceBand: map[string]int{confidenceBandLow: 2}})
	require.Equal(t, 3, report.TotalRelations)
	require.Equal(t, 1, report.ResolvedRelations)
	require.Equal(t, 2, report.UnresolvedRelations)
	require.Equal(t, map[string]int{"a": 1, "b": 2}, report.ByOrigin)
	require.Equal(t, map[string]int{confidenceBandLow: 2}, report.ByConfidenceBand)
}
