package resolution

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestCandidateDecisionAppliesStableEvidence verifies deterministic callable candidate persistence.
func TestCandidateDecisionAppliesStableEvidence(t *testing.T) {
	first := callableNode("a")
	second := callableNode("b")
	nonCallable := &basetypes.Node{ID: "type", Kind: basetypes.KindType}
	edge := callEdge()
	decision := CandidateDecision([]Candidate{
		{Node: second, MatchType: "name", Reason: "fallback"},
		{Node: first, MatchType: "receiver", Reason: "typed"},
		{Node: second, MatchType: "duplicate", Reason: "ignored"},
		{Node: nonCallable, MatchType: "invalid", Reason: "ignored"},
	}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "fallback")
	result := decision.Apply(edge)
	if !result.Changed || !result.StateChanged || !result.MetadataChanged || !result.NeedsReindex {
		t.Fatalf("apply result = %#v", result)
	}
	if edge.ResolutionState != basetypes.ResolutionAmbiguous {
		t.Fatalf("state = %v, want ambiguous", edge.ResolutionState)
	}
	assertCandidateIDs(t, edge, []string{"a", "b"})
	if edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusActive ||
		edge.Meta[basetypes.MetaResolverReason] != "fallback" {
		t.Fatalf("candidate metadata = %#v", edge.Meta)
	}
	if repeated := decision.Apply(edge); repeated.Changed {
		t.Fatalf("repeated apply changed edge: %#v", repeated)
	}
}

// TestResolvedDecisionClearsCandidates verifies exact decisions replace candidate state atomically.
func TestResolvedDecisionClearsCandidates(t *testing.T) {
	edge := callEdge()
	edge.Meta = map[string]any{
		basetypes.MetaCandidateIDs: []string{"old"}, basetypes.MetaCandidateStatus: basetypes.CandidateStatusConflict,
	}
	target := callableNode("target")
	result := ResolvedDecision(target, basetypes.EvidenceReceiverType, basetypes.OriginASTResolved, "typed").Apply(edge)
	if !result.TargetChanged || !result.StateChanged || !result.NeedsReindex {
		t.Fatalf("apply result = %#v", result)
	}
	if edge.To != target.ID || edge.ResolutionState != basetypes.ResolutionResolved {
		t.Fatalf("resolved edge = %#v", edge)
	}
	for _, key := range []string{
		basetypes.MetaCandidateIDs, basetypes.MetaCandidateCount, basetypes.MetaCandidateEvidence,
		basetypes.MetaCandidateSource, basetypes.MetaCandidateStatus,
	} {
		if _, exists := edge.Meta[key]; exists {
			t.Fatalf("stale candidate key %q remains", key)
		}
	}
}

// TestRefineCandidateSet verifies monotonic set transitions and explicit expansion.
func TestRefineCandidateSet(t *testing.T) {
	first := Candidate{Node: callableNode("first")}
	second := Candidate{Node: callableNode("second")}
	third := Candidate{Node: callableNode("third")}
	tests := []struct {
		name      string
		proposed  []Candidate
		existing  []string
		expand    bool
		wantState CandidateRefinementState
		wantIDs   []string
	}{
		{name: "inactive", proposed: []Candidate{second, first}, wantState: RefinementInactive, wantIDs: []string{"first", "second"}},
		{name: "narrowed", proposed: []Candidate{third, second}, existing: []string{"first", "second"}, wantState: RefinementNarrowed, wantIDs: []string{"second"}},
		{name: "unchanged", proposed: []Candidate{second, first, third}, existing: []string{"first", "second"}, wantState: RefinementUnchanged, wantIDs: []string{"first", "second"}},
		{name: "conflict", proposed: []Candidate{third}, existing: []string{"first"}, wantState: RefinementConflict},
		{name: "expanded", proposed: []Candidate{third, first}, existing: []string{"first"}, expand: true, wantState: RefinementExpanded, wantIDs: []string{"first", "third"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := RefineCandidateSet(test.proposed, test.existing, test.expand)
			if got.State != test.wantState || !reflect.DeepEqual(candidateIDs(got.Candidates), test.wantIDs) {
				t.Fatalf("refinement = %#v, ids = %v", got, candidateIDs(got.Candidates))
			}
		})
	}
}

// TestCandidateDecisionPreservesResolvedAndConflictingEvidence verifies monotonic edge boundaries.
func TestCandidateDecisionPreservesResolvedAndConflictingEvidence(t *testing.T) {
	resolved := callEdge()
	resolved.To = "resolved"
	resolved.ResolutionState = basetypes.ResolutionResolved
	weak := CandidateDecision([]Candidate{{Node: callableNode("weak")}}, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative, "weak")
	if result := weak.Apply(resolved); result.Changed || resolved.To != "resolved" {
		t.Fatalf("resolved edge was downgraded: %#v, result = %#v", resolved, result)
	}

	edge := callEdge()
	CandidateDecision([]Candidate{{Node: callableNode("first")}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "first").Apply(edge)
	beforeIDs := ExistingCandidateIDs(edge)
	conflict := CandidateDecision([]Candidate{{Node: callableNode("second")}}, basetypes.EvidenceReceiverType, basetypes.OriginASTInferred, "typed_conflict")
	result := conflict.Apply(edge)
	if !result.Changed || !reflect.DeepEqual(ExistingCandidateIDs(edge), beforeIDs) {
		t.Fatalf("conflict replaced candidates: %#v, result = %#v", edge, result)
	}
	if edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusConflict ||
		edge.Meta[basetypes.MetaResolverReason] != "typed_conflict" {
		t.Fatalf("conflict metadata = %#v", edge.Meta)
	}
}

// TestTruncatedCandidateDecisionClearsStaleProjection verifies bounded decisions are idempotent.
func TestTruncatedCandidateDecisionClearsStaleProjection(t *testing.T) {
	edge := callEdge()
	CandidateDecision([]Candidate{{Node: callableNode("first")}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "first").Apply(edge)
	decision := TruncatedCandidateDecision(41, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative, "speculative_dispatch", "dynamic_property")
	if result := decision.Apply(edge); !result.Changed {
		t.Fatal("truncated decision did not change edge")
	}
	if len(ExistingCandidateIDs(edge)) != 0 || edge.Meta[basetypes.MetaCandidateCount] != 41 ||
		edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusTruncated {
		t.Fatalf("truncated metadata = %#v", edge.Meta)
	}
	if repeated := decision.Apply(edge); repeated.Changed {
		t.Fatalf("repeated truncated apply changed edge: %#v", repeated)
	}
}

func callableNode(id string) *basetypes.Node {
	return &basetypes.Node{ID: id, Kind: basetypes.KindFunction}
}

func callEdge() *basetypes.Edge {
	return &basetypes.Edge{Kind: basetypes.EdgeCalls, To: "unresolved", ResolutionState: basetypes.ResolutionUnresolved}
}

func candidateIDs(candidates []Candidate) []string {
	if len(candidates) == 0 {
		return nil
	}
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.Node.ID)
	}
	return ids
}

func assertCandidateIDs(t *testing.T, edge *basetypes.Edge, want []string) {
	t.Helper()
	if got := ExistingCandidateIDs(edge); !reflect.DeepEqual(got, want) {
		t.Fatalf("candidate ids = %v, want %v", got, want)
	}
}
