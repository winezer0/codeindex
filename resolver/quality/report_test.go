package quality

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func mustBuildResolutionReport(t *testing.T, graph graph_store.Store) ResolutionReport {
	t.Helper()
	report, err := BuildResolutionReport(context.Background(), graph)
	require.NoError(t, err)
	return report
}

// TestBuildResolutionReport verifies resolution status, structured external, and confidence tier statistics.
func TestBuildResolutionReport(t *testing.T) {
	graph := graph_memory.New()
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "exact", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPResolved})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "fallback", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched, Meta: map[string]any{basetypes.MetaResolverReason: "text_match"}})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative, Meta: map[string]any{basetypes.MetaResolverReason: "speculative_dispatch"}})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "external", Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginTextMatched, Meta: map[string]any{basetypes.MetaResolverReason: "external_text_match"}})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "module", Kind: basetypes.EdgeDependsOnModule, TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal})
	report := mustBuildResolutionReport(t, graph)
	require.Equal(t, 4, report.TotalRelations)
	require.Equal(t, 3, report.ResolvedRelations)
	require.Equal(t, 1, report.UnresolvedRelations)
	require.Equal(t, 1, report.ExternalRelations)
	require.Equal(t, 2, report.LowConfidenceResolved)
	require.Equal(t, 1, report.SpeculativeRelations)
	require.Zero(t, report.MetadataViolations)
	require.Equal(t, 1, report.ByResolverReason["text_match"])
	require.Equal(t, 1, report.ByResolverReason["speculative_dispatch"])
	require.Equal(t, 0.75, report.ResolutionRate())
	require.Equal(t, 0.25, report.SpeculativeRate())
	require.Equal(t, 0.0, report.MetadataViolationRate())
	require.Equal(t, 2.0/3.0, report.LowConfidenceResolvedRate())
	require.Equal(t, 1, report.ByConfidenceBand[confidenceBandHigh])
	require.Equal(t, 0, report.ByConfidenceBand[confidenceBandMedium])
	require.Equal(t, 3, report.ByConfidenceBand[confidenceBandLow])
	require.Equal(t, 1, report.ByOrigin[basetypes.OriginLSPResolved])
	require.Equal(t, 2, report.ByOrigin[basetypes.OriginTextMatched])
}

func TestBuildResolutionReportSQLiteProjectionMatchesMemory(t *testing.T) {
	ctx := context.Background()
	memory := graph_memory.New()
	sqlite, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
	edges := []*basetypes.Edge{
		{From: "a", To: "resolved", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPResolved},
		{From: "a", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative, Meta: map[string]any{basetypes.MetaResolverReason: "speculative_dispatch"}},
		{From: "a", To: "external", Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginTextMatched, Meta: map[string]any{basetypes.MetaResolverReason: "external_text_match"}},
		{From: "a", To: "module", Kind: basetypes.EdgeDependsOnModule, TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal},
	}
	for _, edge := range edges {
		require.NoError(t, memory.AddEdgeContext(ctx, edge))
		require.NoError(t, sqlite.AddEdgeContext(ctx, edge))
	}
	memoryReport, err := BuildResolutionReport(ctx, memory)
	require.NoError(t, err)
	sqliteReport, err := BuildResolutionReport(ctx, sqlite)
	require.NoError(t, err)
	require.Equal(t, memoryReport, sqliteReport)
}

func TestResolutionReportRatesHandleEmptyReport(t *testing.T) {
	var report ResolutionReport
	require.Zero(t, report.SpeculativeRate())
	require.Zero(t, report.MetadataViolationRate())
	require.Zero(t, report.LowConfidenceResolvedRate())
}
func TestResolutionReportValidateQuality(t *testing.T) {
	report := ResolutionReport{TotalRelations: 4, ResolvedRelations: 3, SpeculativeRelations: 1}
	if err := report.ValidateQuality(QualityThresholds{Enabled: true, MinResolutionRate: 0.7, MaxSpeculativeRate: 0.3, MaxMetadataViolationRate: 0}); err != nil {
		t.Fatalf("ValidateQuality: %v", err)
	}
	if err := report.ValidateQuality(QualityThresholds{Enabled: true, MinResolutionRate: 0.9}); err == nil {
		t.Fatal("low resolution rate must fail the quality gate")
	}
	if err := report.ValidateQuality(QualityThresholds{Enabled: true, MaxSpeculativeRate: 0.1}); err == nil {
		t.Fatal("high speculative rate must fail the quality gate")
	}
	if err := report.ValidateQuality(QualityThresholds{Enabled: true, MaxSpeculativeRate: 2}); err == nil {
		t.Fatal("invalid threshold must fail validation")
	}
}

// TestResolutionReportEmpty verifies that an empty graph report has stable zero values and resolution rate.
func TestResolutionReportEmpty(t *testing.T) {
	report := mustBuildResolutionReport(t, graph_memory.New())
	require.Zero(t, report.TotalRelations)
	require.Equal(t, 1.0, report.ResolutionRate())
	require.Empty(t, report.ByOrigin)
	require.Empty(t, report.ByConfidenceBand)
	require.Empty(t, report.ByResolverReason)
}

// TestResolutionReportMerge verifies that multi-repository reports merge stably by field and group.
func TestResolutionReportMerge(t *testing.T) {
	report := ResolutionReport{TotalRelations: 1, ResolvedRelations: 1, SpeculativeRelations: 1, MetadataViolations: 1, ByOrigin: map[string]int{"a": 1}}
	report.Merge(ResolutionReport{TotalRelations: 2, UnresolvedRelations: 2, SpeculativeRelations: 2, MetadataViolations: 3, ByOrigin: map[string]int{"b": 2}, ByConfidenceBand: map[string]int{confidenceBandLow: 2}, ByResolverReason: map[string]int{"reason": 2}})
	require.Equal(t, 3, report.TotalRelations)
	require.Equal(t, 1, report.ResolvedRelations)
	require.Equal(t, 2, report.UnresolvedRelations)
	require.Equal(t, 3, report.SpeculativeRelations)
	require.Equal(t, 4, report.MetadataViolations)
	require.Equal(t, map[string]int{"a": 1, "b": 2}, report.ByOrigin)
	require.Equal(t, map[string]int{confidenceBandLow: 2}, report.ByConfidenceBand)
	require.Equal(t, map[string]int{"reason": 2}, report.ByResolverReason)
}
func TestResolutionReportFlagsUnexplainedLowConfidenceEdge(t *testing.T) {
	report := ResolutionReport{ByOrigin: make(map[string]int), ByConfidenceBand: make(map[string]int), ByResolverReason: make(map[string]int)}
	report.addEdge(&basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative})
	require.Equal(t, 1, report.MetadataViolations)
	require.Equal(t, 1, report.SpeculativeRelations)
}
