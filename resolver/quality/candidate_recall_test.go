package quality

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestCandidateRecallSeparatesAccuracyRecallAndBranchCost verifies audit-oriented metrics.
func TestCandidateRecallSeparatesAccuracyRecallAndBranchCost(t *testing.T) {
	resolvedID := func(name string) string {
		return basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: name, FilePath: "main.go", StartLine: 1, IsResolved: true}.ToNodeID()
	}
	unresolved := func(ids ...string) *basetypes.Edge {
		evidence := make([]basetypes.CandidateEvidence, 0, len(ids))
		for _, id := range ids {
			evidence = append(evidence, basetypes.CandidateEvidence{CandidateID: id, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test candidate"}}})
		}
		return &basetypes.Edge{To: "UNRS::target", Meta: map[string]any{basetypes.MetaCandidateEvidence: evidence}}
	}
	exact := resolvedID("exact")
	wrong := resolvedID("wrong")
	expected := resolvedID("expected")
	report := CandidateRecall([]CallTargetExpectation{
		{Edge: &basetypes.Edge{To: exact}, ExpectedTargetID: exact},
		{Edge: &basetypes.Edge{To: wrong}, ExpectedTargetID: expected},
		{Edge: unresolved("expected", "other"), ExpectedTargetID: "expected"},
		{Edge: unresolved("a", "b", "expected"), ExpectedTargetID: "expected"},
		{Edge: unresolved(), ExpectedTargetID: "missing"},
	})
	if report.LabeledCalls != 5 || report.ResolvedCorrect != 1 || report.IncorrectResolved != 1 || report.NoCandidate != 1 {
		t.Fatalf("outcome report = %#v", report)
	}
	if report.Top1Hits != 1 || report.Top3Hits != 2 || report.Top5Hits != 2 || report.CandidateBranches != 5 || report.MaxCandidateBranch != 3 {
		t.Fatalf("candidate report = %#v", report)
	}
}
