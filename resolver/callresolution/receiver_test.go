package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

type receiverFacts struct {
	types     map[string]string
	scoped    map[string]bool
	promoted  map[string]int
	languages map[string]string
	ancestors map[string]bool
}

func (facts receiverFacts) CandidateType(candidate *basetypes.Node) string {
	return facts.types[candidate.ID]
}

func (facts receiverFacts) ExactScopeMatches(candidate *basetypes.Node, _ string) bool {
	return facts.scoped[candidate.ID]
}

func (facts receiverFacts) PromotedMethodDepth(_ string, candidate *basetypes.Node) (int, bool) {
	depth, ok := facts.promoted[candidate.ID]
	return depth, ok
}

func (facts receiverFacts) CandidateLanguage(candidate *basetypes.Node) string {
	return facts.languages[candidate.ID]
}

func (facts receiverFacts) HasScopedAncestor(_ string, candidate *basetypes.Node) bool {
	return facts.ancestors[candidate.ID]
}

// TestRankReceiver verifies receiver matching precedence and evidence requirements.
func TestRankReceiver(t *testing.T) {
	t.Parallel()
	method := &basetypes.Node{ID: "method", Kind: basetypes.KindMethod}
	tests := []struct {
		name       string
		request    ReceiverRequest
		candidate  *basetypes.Node
		wantRank   int
		wantOrigin string
		wantOK     bool
	}{
		{name: "missing facts", request: ReceiverRequest{ReceiverType: "Child"}, candidate: method},
		{name: "exact scoped", request: ReceiverRequest{ReceiverType: "Child", Facts: receiverFacts{types: map[string]string{"method": "Child"}, scoped: map[string]bool{"method": true}}}, candidate: method, wantOrigin: basetypes.OriginASTResolved, wantOK: true},
		{name: "exact scope conflict", request: ReceiverRequest{ReceiverType: "Child", Facts: receiverFacts{types: map[string]string{"method": "Child"}}}, candidate: method},
		{name: "promoted go", request: ReceiverRequest{ReceiverType: "Child", Facts: receiverFacts{types: map[string]string{"method": "Base"}, promoted: map[string]int{"method": 2}, languages: map[string]string{"method": basetypes.LanguageGo}}}, candidate: method, wantRank: 2, wantOrigin: basetypes.OriginASTResolved, wantOK: true},
		{name: "promoted non go", request: ReceiverRequest{ReceiverType: "Child", Facts: receiverFacts{types: map[string]string{"method": "Base"}, promoted: map[string]int{"method": 2}, languages: map[string]string{"method": basetypes.LanguageJava}}}, candidate: method},
		{name: "inherited", request: ReceiverRequest{ReceiverType: "Child", Facts: receiverFacts{types: map[string]string{"method": "Base"}, languages: map[string]string{"method": basetypes.LanguageJava}, ancestors: map[string]bool{"method": true}}}, candidate: method, wantRank: inheritedReceiverRank, wantOrigin: basetypes.OriginASTResolved, wantOK: true},
		{name: "relation without language", request: ReceiverRequest{ReceiverType: "Child", Facts: receiverFacts{types: map[string]string{"method": "Base"}, ancestors: map[string]bool{"method": true}}}, candidate: method},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rank, origin, ok := RankReceiver(test.request, test.candidate)
			if rank != test.wantRank || origin != test.wantOrigin || ok != test.wantOK {
				t.Fatalf("RankReceiver() = (%d, %q, %t), want (%d, %q, %t)", rank, origin, ok, test.wantRank, test.wantOrigin, test.wantOK)
			}
		})
	}
}

// TestSelectReceiver verifies kind filtering, rank selection, and ambiguity rejection.
func TestSelectReceiver(t *testing.T) {
	t.Parallel()
	exact := &basetypes.Node{ID: "exact", Kind: basetypes.KindMethod}
	promoted := &basetypes.Node{ID: "promoted", Kind: basetypes.KindMethod}
	nonMethod := &basetypes.Node{ID: "type", Kind: basetypes.KindType}
	other := &basetypes.Node{ID: "other", Kind: basetypes.KindMethod}
	facts := receiverFacts{
		types:  map[string]string{"exact": "Child", "promoted": "Base", "type": "Child"},
		scoped: map[string]bool{"exact": true, "type": true}, promoted: map[string]int{"promoted": 1},
		languages: map[string]string{"promoted": basetypes.LanguageGo},
	}
	tests := []struct {
		name       string
		candidates []*basetypes.Node
		facts      receiverFacts
		wantID     string
	}{
		{name: "best rank", candidates: []*basetypes.Node{promoted, nonMethod, exact}, facts: facts, wantID: "exact"},
		{name: "same node duplicate", candidates: []*basetypes.Node{exact, exact}, facts: facts, wantID: "exact"},
		{name: "best rank tie", candidates: []*basetypes.Node{exact, other}, facts: receiverFacts{types: map[string]string{"exact": "Child", "other": "Child"}, scoped: map[string]bool{"exact": true, "other": true}}},
		{name: "no match", candidates: []*basetypes.Node{nonMethod}, facts: facts},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := SelectReceiver(ReceiverRequest{Candidates: test.candidates, ReceiverType: "Child", Facts: test.facts})
			if result.Candidate == nil && test.wantID == "" {
				return
			}
			if result.Candidate == nil || result.Candidate.ID != test.wantID || result.Origin != basetypes.OriginASTResolved {
				t.Fatalf("SelectReceiver() = %#v, want candidate %q", result, test.wantID)
			}
		})
	}
}
