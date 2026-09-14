package resolution

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestCandidateDecisionAppliesStableEvidence verifies deterministic relation candidate persistence.
func TestCandidateDecisionAppliesStableEvidence(t *testing.T) {
	first := callableNode("a")
	second := callableNode("b")
	typeCandidate := &basetypes.Node{ID: "type", Kind: basetypes.KindType}
	edge := callEdge()
	decision := CandidateDecision([]Candidate{
		{Node: second, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchName, "fallback", basetypes.OriginTextMatched, basetypes.EvidenceHeuristic, "", "")}},
		{Node: first, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchReceiverType, "typed", basetypes.OriginASTInferredFallback, basetypes.EvidenceReceiverType, "", "")}},
		{Node: second, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchNameOrPath, "duplicate", basetypes.OriginTextMatched, basetypes.EvidenceHeuristic, "", "")}},
		{Node: typeCandidate, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchName, "type name", basetypes.OriginTextMatched, basetypes.EvidenceHeuristic, "", "")}},
	}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "fallback")
	result := decision.Apply(edge)
	if !result.Changed || !result.StateChanged || !result.MetadataChanged || !result.NeedsReindex {
		t.Fatalf("apply result = %#v", result)
	}
	if edge.ResolutionState != basetypes.ResolutionAmbiguous {
		t.Fatalf("state = %v, want ambiguous", edge.ResolutionState)
	}
	assertCandidateIDs(t, edge, []string{"a", "b", "type"})
	if edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusActive ||
		edge.Meta[basetypes.MetaResolverReason] != "fallback" {
		t.Fatalf("candidate metadata = %#v", edge.Meta)
	}
	if repeated := decision.Apply(edge); repeated.Changed {
		t.Fatalf("repeated apply changed edge: %#v", repeated)
	}
}

// TestCandidateDecisionPersistsRuntimeRankOrder verifies relevance before stable ID fallback.
func TestCandidateDecisionPersistsRuntimeRankOrder(t *testing.T) {
	edge := callEdge()
	decision := CandidateDecision([]Candidate{
		{Node: callableNode("alphabetical-first"), Rank: 10},
		{Node: callableNode("ranked-first"), Rank: 30},
	}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "ranked")
	decision.Apply(edge)
	if ids := ExistingCandidateIDs(edge); !reflect.DeepEqual(ids, []string{"ranked-first", "alphabetical-first"}) {
		t.Fatalf("ranked candidate IDs = %#v", ids)
	}
}

// TestResolvedDecisionPreservesWinningSupport verifies candidate evidence survives promotion.
func TestResolvedDecisionPreservesWinningSupport(t *testing.T) {
	target := callableNode("winner")
	edge := callEdge()
	support := Support(basetypes.CandidateMatchReceiverType, "typed", basetypes.OriginASTInferredFallback, basetypes.EvidenceReceiverType, "", "")
	CandidateDecision([]Candidate{{Node: target, Supports: []basetypes.CandidateSupport{support}}}, basetypes.EvidenceReceiverType, basetypes.OriginASTInferredFallback, "candidate").Apply(edge)
	ResolvedDecision(target, basetypes.EvidenceReceiverType, basetypes.OriginASTResolved, "resolved").Apply(edge)
	if _, exists := edge.Meta[basetypes.MetaCandidateEvidence]; exists {
		t.Fatal("resolved edge retained candidate evidence")
	}
	got, err := basetypes.DecodeResolutionSupports(edge.Meta[basetypes.MetaResolutionSupports])
	if err != nil || !reflect.DeepEqual(got, []basetypes.CandidateSupport{support}) {
		t.Fatalf("resolution supports = %#v, err = %v", got, err)
	}
}

// TestCandidateDecisionMergesStrongerDuplicateEvidence verifies rank replacement across providers.
func TestCandidateDecisionMergesStrongerDuplicateEvidence(t *testing.T) {
	edge := callEdge()
	node := callableNode("same")
	CandidateDecision([]Candidate{{Node: node, Rank: 10, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchName, "weak", basetypes.OriginTextMatched, basetypes.EvidenceHeuristic, "", "")}}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, "weak").Apply(edge)
	CandidateDecision([]Candidate{{Node: node, Rank: 30, Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchReceiverType, "strong", basetypes.OriginASTInferredFallback, basetypes.EvidenceReceiverType, "", "")}}}, basetypes.EvidenceReceiverType, basetypes.OriginASTInferredFallback, "strong").Apply(edge)
	evidence, ok := edge.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
	if !ok || len(evidence) != 1 || len(evidence[0].Supports) != 2 {
		t.Fatalf("merged candidate evidence = %#v", edge.Meta[basetypes.MetaCandidateEvidence])
	}
}

// TestBoundedCandidateDecisionDiscardsOverLimit verifies over-limit candidates are left for AI analysis.
func TestBoundedCandidateDecisionDiscardsOverLimit(t *testing.T) {
	edge := callEdge()
	candidates := make([]Candidate, 0, DefaultCandidateLimit+1)
	for index := 0; index <= DefaultCandidateLimit; index++ {
		candidates = append(candidates, Candidate{Node: callableNode(string(rune('a' + index))), Rank: index})
	}
	BoundedCandidateDecision(candidates, DefaultCandidateLimit, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative, "bounded").Apply(edge)
	if len(ExistingCandidateIDs(edge)) != 0 || edge.Meta[basetypes.MetaCandidateCount] != 0 || edge.Meta[basetypes.MetaCandidateTotal] != DefaultCandidateLimit+1 ||
		edge.Meta[basetypes.MetaCandidateLimit] != DefaultCandidateLimit || edge.Meta[basetypes.MetaCandidateTruncated] != true ||
		edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusTruncated ||
		edge.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonCandidateLimitExceeded {
		t.Fatalf("bounded metadata = %#v", edge.Meta)
	}
}

// TestBoundedCandidateDecisionKeepsAllCandidatesWithinLimit verifies no Top-K projection is applied.
func TestBoundedCandidateDecisionKeepsAllCandidatesWithinLimit(t *testing.T) {
	edge := callEdge()
	candidates := make([]Candidate, 0, DefaultCandidateLimit)
	for index := 0; index < DefaultCandidateLimit; index++ {
		candidates = append(candidates, Candidate{Node: callableNode(string(rune('a' + index))), Rank: index})
	}
	BoundedCandidateDecision(candidates, DefaultCandidateLimit, basetypes.EvidenceHeuristic, basetypes.OriginSpeculative, "bounded").Apply(edge)
	if len(ExistingCandidateIDs(edge)) != DefaultCandidateLimit || edge.Meta[basetypes.MetaCandidateTotal] != DefaultCandidateLimit ||
		edge.Meta[basetypes.MetaCandidateLimit] != DefaultCandidateLimit || edge.Meta[basetypes.MetaCandidateTruncated] != nil {
		t.Fatalf("bounded metadata = %#v", edge.Meta)
	}
}

// TestResolvedDecisionClearsCandidates verifies exact decisions replace candidate state atomically.
func TestResolvedDecisionClearsCandidates(t *testing.T) {
	edge := callEdge()
	edge.Meta = map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "old", Supports: []basetypes.CandidateSupport{Support(basetypes.CandidateMatchName, "old", basetypes.OriginTextMatched, basetypes.EvidenceHeuristic, "", "")}}}, basetypes.MetaCandidateStatus: basetypes.CandidateStatusConflict}
	target := callableNode("target")
	result := ResolvedDecision(target, basetypes.EvidenceReceiverType, basetypes.OriginASTResolved, "typed").Apply(edge)
	if !result.TargetChanged || !result.StateChanged || !result.NeedsReindex {
		t.Fatalf("apply result = %#v", result)
	}
	if edge.To != target.ID || edge.ResolutionState != basetypes.ResolutionResolved {
		t.Fatalf("resolved edge = %#v", edge)
	}
	for _, key := range []string{
		basetypes.MetaCandidateCount, basetypes.MetaCandidateEvidence,
		basetypes.MetaCandidateSource, basetypes.MetaCandidateStatus, basetypes.MetaCandidateTotal,
		basetypes.MetaCandidateLimit, basetypes.MetaCandidateTruncated,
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
	if len(ExistingCandidateIDs(edge)) != 0 || edge.Meta[basetypes.MetaCandidateCount] != 0 ||
		edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusTruncated ||
		edge.Meta[basetypes.MetaCandidateTotal] != 41 || edge.Meta[basetypes.MetaCandidateTruncated] != true || edge.Meta[basetypes.MetaCandidateLimit] != nil {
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
