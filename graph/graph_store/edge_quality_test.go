package graph_store

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestSummarizeEdgeQualityKeepsCandidatesUnresolved(t *testing.T) {
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, ResolutionEvidence: basetypes.EvidenceSystemCatalog},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallableFallback: true}},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls},
		{From: "a", To: "e", Kind: basetypes.EdgeReads, Meta: map[string]any{basetypes.MetaCandidateCount: 1}},
		{From: "a", To: "f", Kind: basetypes.EdgeReads, Origin: basetypes.OriginSpeculative},
		{From: "a", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCandidateCount: 1}},
		{From: "a", Kind: basetypes.EdgeReferences},
		nil,
	}
	edges[5].SetTarget(unresolved)
	unresolved.ScopeID = "repo"
	edges[6].SetTarget(unresolved)
	got := SummarizeEdgeQuality(edges)
	want := EdgeQualityStats{
		TotalEdgeCount: 7, ResolvedEdgeCount: 5, UnresolvedEdgeCount: 2,
		CandidateEvidenceEdgeCount: 1, VirtualUnresolvedTargetCount: 2,
		ResolvedCandidateEvidenceCount: 1, SpeculativeResolvedEdgeCount: 1,
		SelectionCandidateResidueCount: 1,
		CallEdgeCount:                  4, ResolvedCallEdgeCount: 3, UnresolvedCallEdgeCount: 1,
		ExactCatalogResolvedCount: 1, CallableFallbackResolvedCount: 1,
	}
	if got != want {
		t.Fatalf("SummarizeEdgeQuality() = %+v, want %+v", got, want)
	}
}

func TestSummarizeEdgeQualityUsesStructuredStateAndCandidatePurpose(t *testing.T) {
	audit := basetypes.CandidateEvidence{CandidateID: "impl", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchDynamicDispatch, ResolutionEvidence: basetypes.EvidenceHeuristic, Reason: basetypes.ResolverReasonSpeculativeDispatch}}}
	got := SummarizeEdgeQuality([]*basetypes.Edge{
		{From: "a", To: "NODE::ambiguous", ResolutionState: basetypes.ResolutionAmbiguous},
		{From: "a", To: "NODE::resolved", ResolutionState: basetypes.ResolutionResolved, Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{audit}}},
	})
	if got.ResolvedEdgeCount != 1 || got.UnresolvedEdgeCount != 1 || got.AuditCandidateEvidenceCount != 1 || got.SelectionCandidateResidueCount != 0 {
		t.Fatalf("structured quality = %+v", got)
	}
}

func TestSummarizeEdgeQualityUsesCallFlowKinds(t *testing.T) {
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeInstantiates},
		{From: "a", Kind: basetypes.EdgeInstantiates},
		{From: "a", To: "c", Kind: basetypes.EdgeImplements},
	}
	edges[1].SetTarget(unresolved)
	got := SummarizeEdgeQuality(edges)
	if got.CallEdgeCount != 2 || got.ResolvedCallEdgeCount != 1 || got.UnresolvedCallEdgeCount != 1 {
		t.Fatalf("call-flow quality = %+v, want total/resolved/unresolved 2/1/1", got)
	}
}
