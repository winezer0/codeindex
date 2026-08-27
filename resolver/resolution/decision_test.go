package resolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestCandidateDecisionAppliesStableEvidence verifies deterministic candidate persistence.
func TestCandidateDecisionAppliesStableEvidence(t *testing.T) {
	first := &basetypes.Node{ID: "a"}
	second := &basetypes.Node{ID: "b"}
	edge := &basetypes.Edge{}
	decision := CandidateDecision([]Candidate{
		{Node: second, MatchType: "name", Reason: "fallback"},
		{Node: first, MatchType: "receiver", Reason: "typed"},
		{Node: second, MatchType: "duplicate", Reason: "ignored"},
	}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "fallback")
	decision.Apply(edge)
	if edge.ResolutionState != basetypes.ResolutionAmbiguous {
		t.Fatalf("state = %v, want ambiguous", edge.ResolutionState)
	}
	ids, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	if len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
		t.Fatalf("candidate ids = %#v, want [a b]", ids)
	}
}

// TestResolvedDecisionClearsCandidates verifies exact decisions replace candidate state.
func TestResolvedDecisionClearsCandidates(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateIDs: []string{"old"}}}
	target := &basetypes.Node{ID: "target"}
	ResolvedDecision(target, basetypes.EvidenceReceiverType, basetypes.OriginASTResolved, "typed").Apply(edge)
	if edge.To != target.ID || edge.ResolutionState != basetypes.ResolutionResolved {
		t.Fatalf("resolved edge = %#v", edge)
	}
	if _, exists := edge.Meta[basetypes.MetaCandidateIDs]; exists {
		t.Fatal("stale candidate ids remain")
	}
}

// TestRefineCandidatesIsMonotonic verifies later providers cannot widen or replace prior candidates.
func TestRefineCandidatesIsMonotonic(t *testing.T) {
	first := &basetypes.Node{ID: "first"}
	second := &basetypes.Node{ID: "second"}
	third := &basetypes.Node{ID: "third"}
	refined, active := RefineCandidates([]*basetypes.Node{second, third}, []string{first.ID, second.ID})
	if !active || len(refined) != 1 || refined[0] != second {
		t.Fatalf("refined candidates = %#v, active = %v", refined, active)
	}
	refined, active = RefineCandidates([]*basetypes.Node{third}, []string{first.ID})
	if !active || len(refined) != 0 {
		t.Fatalf("disjoint refinement = %#v, active = %v", refined, active)
	}
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateIDs: []string{first.ID, second.ID}}}
	ids := ExistingCandidateIDs(edge)
	if len(ids) != 2 || ids[0] != first.ID || ids[1] != second.ID {
		t.Fatalf("existing candidate ids = %#v", ids)
	}
}
