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
	candidates := []*basetypes.Node{{ID: "kept", ArgCount: &one}, {ID: "rejected", ArgCount: &one}, {ID: "unknown", ArgCount: &one}, {ID: "arity", ArgCount: &two}, nil}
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
	if len(result.Retained) != 2 || result.Retained[0].ID != "kept" || result.Retained[1].ID != "unknown" || len(result.Rejected) != 1 || len(result.Indeterminate) != 1 {
		t.Fatalf("Filter() = %#v", result)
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
