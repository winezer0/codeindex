package resolution

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestAdjudicateProposals verifies capability boundaries and deterministic outcomes.
func TestAdjudicateProposals(t *testing.T) {
	a, b := callableNode("a"), callableNode("b")
	discovery := Proposal{Capability: CapabilityDiscovery, Candidates: []Candidate{{Node: a}, {Node: b}}, Evidence: basetypes.EvidenceHeuristic, Origin: basetypes.OriginTextMatched, Reason: "discover"}
	tests := []struct {
		name      string
		proposals []Proposal
		wantState basetypes.ResolutionState
		wantIDs   []string
		conflict  bool
	}{
		{name: "single discovery stays unresolved", proposals: []Proposal{{Capability: CapabilityDiscovery, Candidates: []Candidate{{Node: a}}, Evidence: basetypes.EvidenceHeuristic, Origin: basetypes.OriginTextMatched, Reason: "discover"}}, wantState: basetypes.ResolutionUnresolved, wantIDs: []string{"a"}},
		{name: "single strong discovery upgrades", proposals: []Proposal{{Capability: CapabilityDiscovery, Candidates: []Candidate{{Node: a, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchCodeUnit, "same unit", basetypes.OriginASTResolved, basetypes.EvidenceLexicalScope, "", "a")}}}, Evidence: basetypes.EvidenceLexicalScope, Origin: basetypes.OriginASTResolved, Reason: "discover"}}, wantState: basetypes.ResolutionResolved},
		{name: "explicit conflict narrows to one", proposals: []Proposal{discovery, {Capability: CapabilityNarrowing, RejectedIDs: []string{"b"}, Reason: "arity_conflict"}}, wantState: basetypes.ResolutionUnresolved, wantIDs: []string{"a"}},
		{name: "explicit conflict removes sole candidate", proposals: []Proposal{{Capability: CapabilityDiscovery, Candidates: []Candidate{{Node: a}}, Evidence: basetypes.EvidenceHeuristic, Origin: basetypes.OriginTextMatched, Reason: "discover"}, {Capability: CapabilityNarrowing, RejectedIDs: []string{"a"}, Reason: "arity_conflict"}}, wantState: basetypes.ResolutionUnresolved},
		{name: "authoritative unique upgrades", proposals: []Proposal{discovery, {Capability: CapabilityAuthoritative, Target: a, Evidence: basetypes.EvidenceExplicitImport, Origin: basetypes.OriginASTResolved, Reason: "binding"}}, wantState: basetypes.ResolutionResolved},
		{name: "authoritative disagreement conflicts", proposals: []Proposal{{Capability: CapabilityAuthoritative, Target: b, Origin: basetypes.OriginASTResolved, Reason: "binding"}, {Capability: CapabilityAuthoritative, Target: a, Origin: basetypes.OriginASTResolved, Reason: "binding"}}, wantState: basetypes.ResolutionAmbiguous, wantIDs: []string{"a", "b"}, conflict: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := AdjudicateProposals(test.proposals, basetypes.DefaultPersistedCandidateLimit)
			if err != nil {
				t.Fatal(err)
			}
			if got.State != test.wantState || got.Conflict != test.conflict || !reflect.DeepEqual(candidateIDs(got.Candidates), test.wantIDs) {
				t.Fatalf("decision = %#v, ids = %v", got, candidateIDs(got.Candidates))
			}
		})
	}
}

// TestAdjudicateProposalsRejectsCapabilityEscalation verifies provider permissions.
func TestAdjudicateProposalsRejectsCapabilityEscalation(t *testing.T) {
	_, err := AdjudicateProposals([]Proposal{{Capability: CapabilityDiscovery, Target: callableNode("target")}}, 10)
	if err == nil {
		t.Fatal("discovery target upgrade was accepted")
	}
}
