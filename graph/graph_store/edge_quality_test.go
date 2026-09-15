package graph_store

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestSummarizeEdgeQualityKeepsCandidatesUnresolved(t *testing.T) {
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, ResolutionEvidence: basetypes.EvidenceSystemCatalog},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallableFallback: true}},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls},
		{From: "a", To: unresolved, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCandidateCount: 1}},
		{From: "a", To: "repo::" + unresolved, Kind: basetypes.EdgeReferences},
		nil,
	}
	got := SummarizeEdgeQuality(edges)
	want := EdgeQualityStats{
		TotalEdgeCount: 5, ResolvedEdgeCount: 3, UnresolvedEdgeCount: 2,
		CandidateEvidenceEdgeCount: 1, VirtualUnresolvedTargetCount: 2,
		CallEdgeCount: 4, ResolvedCallEdgeCount: 3, UnresolvedCallEdgeCount: 1,
		ExactCatalogResolvedCount: 1, CallableFallbackResolvedCount: 1,
	}
	if got != want {
		t.Fatalf("SummarizeEdgeQuality() = %+v, want %+v", got, want)
	}
}
