package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/quality"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateGapReportMemorySQLiteParity verifies diagnostics use identical restored candidate facts.
func TestCandidateGapReportMemorySQLiteParity(t *testing.T) {
	ctx := context.Background()
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing", Language: basetypes.LanguageGo, IsResolved: false}).ToNodeID()
	edges := []*basetypes.Edge{
		{From: "caller", To: unresolved, Kind: basetypes.EdgeCalls},
		{From: "caller", To: unresolved, Kind: basetypes.EdgeCalls, Line: 2, Meta: candidateMeta("target")},
	}
	memory := graph_memory.New()
	require.NoError(t, memory.AddBatchContext(ctx, nil, edges))
	sqlite, err := Open(filepath.Join(t.TempDir(), "candidate-gap.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
	require.NoError(t, sqlite.AddBatchContext(ctx, nil, edges))
	memoryEdges, err := graph_store.ReadAllEdgesStrict(ctx, memory)
	require.NoError(t, err)
	sqliteEdges, err := graph_store.ReadAllEdgesStrict(ctx, sqlite)
	require.NoError(t, err)
	require.Equal(t, candidateGapReport(memoryEdges), candidateGapReport(sqliteEdges))
}

// candidateGapReport evaluates a common edge snapshot.
func candidateGapReport(edges []*basetypes.Edge) quality.CandidateGapReport {
	observations := make([]quality.CandidateGapObservation, 0, len(edges))
	for _, edge := range edges {
		observations = append(observations, quality.CandidateGapObservation{Language: basetypes.LanguageGo, Edge: edge})
	}
	return quality.AnalyzeCandidateGaps(observations)
}
