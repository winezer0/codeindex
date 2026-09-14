package candidatepipeline

import (
	"testing"

	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
)

// TestFilter verifies stable filtering and outcome accounting.
func TestFilter(t *testing.T) {
	one := basetypes.ExactArity(1)
	two := basetypes.ExactArity(2)
	candidates := []*basetypes.Node{{ID: "kept", ArgCount: &one}, {ID: "rejected", ArgCount: &one}, {ID: "unknown", ArgCount: &one}, {ID: "arity", ArgCount: &two}, {ID: "invalid"}, nil}
	result := Filter(Input{
		Candidates: candidates, CallArity: one, HasCallArity: true,
		IsCallable: func(candidate *basetypes.Node) bool { return candidate.ID != "invalid" },
		PolicyDecision: func(candidate *basetypes.Node) callablepolicy.Decision {
			switch candidate.ID {
			case "rejected":
				return callablepolicy.Decision{Compatibility: callablepolicy.Rejected}
			case "unknown":
				return callablepolicy.Decision{Compatibility: callablepolicy.Indeterminate}
			default:
				return callablepolicy.Decision{Compatibility: callablepolicy.Compatible}
			}
		},
		DeclarationArity: func(candidate *basetypes.Node) (basetypes.ArityRange, bool) { return *candidate.ArgCount, true },
	})
	if len(result.Retained) != 2 || result.Retained[0].ID != "kept" || result.Retained[1].ID != "unknown" || len(result.Rejected) != 3 || len(result.Indeterminate) != 1 {
		t.Fatalf("Filter() = %#v", result)
	}
	if result.Rejected[1].Candidate.ID != "arity" || result.Rejected[1].Reason != basetypes.CandidateExclusionArityConflict || result.Rejected[2].ExclusionReason != basetypes.CandidateExclusionNameConflict {
		t.Fatalf("rejections = %#v", result.Rejected)
	}
}

// TestFilterPreservesUnknownFacts verifies the conservative empty-adapter contract.
func TestFilterPreservesUnknownFacts(t *testing.T) {
	candidate := &basetypes.Node{ID: "candidate"}
	result := Filter(Input{Candidates: []*basetypes.Node{candidate}})
	if len(result.Retained) != 1 || result.Retained[0] != candidate {
		t.Fatalf("Filter() = %#v", result)
	}
}

func TestFilterArgumentTypesExcludeOnlyExplicitConflict(t *testing.T) {
	matching := &basetypes.Node{ID: "matching"}
	unknown := &basetypes.Node{ID: "unknown"}
	conflicting := &basetypes.Node{ID: "conflicting"}
	result := Filter(Input{
		Candidates: []*basetypes.Node{matching, unknown, conflicting}, ArgumentTypes: []string{"string"},
		DeclarationTypes: func(candidate *basetypes.Node) []string {
			switch candidate.ID {
			case "matching":
				return []string{"string"}
			case "conflicting":
				return []string{"int"}
			default:
				return nil
			}
		},
	})
	if len(result.Retained) != 2 || len(result.Rejected) != 1 || result.Rejected[0].ExclusionReason != basetypes.CandidateExclusionArgumentTypeConflict {
		t.Fatalf("Filter() = %#v", result)
	}
}

func TestPolicyExclusionReasonUsesEvidenceDimension(t *testing.T) {
	tests := []struct{ reason, language, want string }{
		{callablepolicy.ReasonFileVisibilityConflict, basetypes.LanguageTypeScript, basetypes.CandidateExclusionUnitIdentityConflict},
		{callablepolicy.ReasonPackageVisibilityConflict, basetypes.LanguageGo, basetypes.CandidateExclusionPackagePathConflict},
		{callablepolicy.ReasonInternalVisibilityConflict, basetypes.LanguageGo, basetypes.CandidateExclusionAccessBoundaryConflict},
		{callablepolicy.ReasonInternalVisibilityConflict, basetypes.LanguageCSharp, basetypes.CandidateExclusionBuildIdentityConflict},
	}
	for _, test := range tests {
		if got := policyExclusionReason(test.reason, test.language); got != test.want {
			t.Fatalf("policyExclusionReason(%q, %q) = %q, want %q", test.reason, test.language, got, test.want)
		}
	}
}

// TestFilterReportsTruncation verifies bounded retained candidates.
func TestFilterReportsTruncation(t *testing.T) {
	first := &basetypes.Node{ID: "first"}
	second := &basetypes.Node{ID: "second"}
	result := Filter(Input{Candidates: []*basetypes.Node{first, second}, Limit: 1})
	if !result.Truncated || result.Total != 2 || result.Limit != 1 || len(result.Retained) != 0 {
		t.Fatalf("Filter() = %#v", result)
	}
}

// TestEvaluationCloneIsolatesSlices verifies cached evaluations cannot be mutated by callers.
func TestEvaluationCloneIsolatesSlices(t *testing.T) {
	node := &basetypes.Node{ID: "node"}
	original := Evaluation{Retained: []*basetypes.Node{node}, Rejected: []Outcome{{Candidate: node, Reason: "rejected"}}, Indeterminate: []Outcome{{Candidate: node, Reason: "unknown"}}}
	cloned := original.Clone()
	cloned.Retained[0], cloned.Rejected[0].Reason, cloned.Indeterminate[0].Reason = nil, "changed", "changed"
	if original.Retained[0] == nil || original.Rejected[0].Reason != "rejected" || original.Indeterminate[0].Reason != "unknown" {
		t.Fatalf("Clone() mutated source: %#v", original)
	}
}
