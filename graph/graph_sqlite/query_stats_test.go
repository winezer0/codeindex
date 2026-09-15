package graph_sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestEdgeQualityStatsQueryContext(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	candidate := basetypes.CandidateEvidence{CandidateID: "b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "same name"}}}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}, []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, ResolutionEvidence: basetypes.EvidenceSystemCatalog},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallableFallback: true}},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls},
		{From: "a", To: unresolved, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCandidateCount: 1, basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{candidate}}},
		{From: "a", To: "repo::" + unresolved, Kind: basetypes.EdgeReferences},
	}))
	got, err := store.EdgeQualityStatsQueryContext(t.Context(), graph_store.EdgeQuery{})
	require.NoError(t, err)
	require.Equal(t, graph_store.EdgeQualityStats{
		TotalEdgeCount: 5, ResolvedEdgeCount: 3, UnresolvedEdgeCount: 2,
		CandidateEvidenceEdgeCount: 1, VirtualUnresolvedTargetCount: 2,
		CallEdgeCount: 4, ResolvedCallEdgeCount: 3, UnresolvedCallEdgeCount: 1,
		ExactCatalogResolvedCount: 1, CallableFallbackResolvedCount: 1,
	}, got)
}

func TestEdgeQualityStatsQueryContextUsesCallFlowKinds(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}, []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeInstantiates},
		{From: "a", To: unresolved, Kind: basetypes.EdgeInstantiates},
		{From: "a", To: "c", Kind: basetypes.EdgeImplements},
	}))
	got, err := store.EdgeQualityStatsQueryContext(t.Context(), graph_store.EdgeQuery{})
	require.NoError(t, err)
	require.Equal(t, 2, got.CallEdgeCount)
	require.Equal(t, 1, got.ResolvedCallEdgeCount)
	require.Equal(t, 1, got.UnresolvedCallEdgeCount)
}

// BenchmarkStatsQueryContext measures aggregate statistics without materializing nodes.
func BenchmarkStatsQueryContext(b *testing.B) {
	store, err := Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	for i := 0; i < 128; i++ {
		if err := store.AddNodeContext(context.Background(), &basetypes.Node{
			ID: fmt.Sprintf("node-%d", i), Kind: basetypes.KindFunction, Name: "run", Language: "go",
		}); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := store.StatsQueryContext(context.Background(), graph_store.NodeQuery{}); err != nil {
			b.Fatal(err)
		}
	}
}
