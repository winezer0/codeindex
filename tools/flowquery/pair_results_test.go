package flowquery

import (
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestGapAppliesToPairRequiresExplicitEndpointScope covers query, root, pair, and unknown scopes.
func TestGapAppliesToPairRequiresExplicitEndpointScope(t *testing.T) {
	context := pairGapContext{sources: []string{"source-a", "source-b"}, targets: []string{"target-a", "target-b"}}
	cases := []struct {
		name   string
		gap    toolscontract.Gap
		source string
		target string
		want   bool
	}{
		{name: "query gap does not attach to a pair", gap: toolscontract.Gap{Scope: analysiscontract.GapScopeQuery}, source: "source-a", target: "target-a"},
		{name: "pair gap matches only its endpoints", gap: toolscontract.Gap{Scope: analysiscontract.GapScopePair, From: "source-a", To: "target-a"}, source: "source-a", target: "target-a", want: true},
		{name: "pair gap does not match a different target", gap: toolscontract.Gap{Scope: analysiscontract.GapScopePair, From: "source-a", To: "target-a"}, source: "source-a", target: "target-b"},
		{name: "pair gap requires both endpoints", gap: toolscontract.Gap{Scope: analysiscontract.GapScopePair, From: "source-a"}, source: "source-a", target: "target-a"},
		{name: "root gap applies to its source", gap: toolscontract.Gap{Scope: analysiscontract.GapScopeRoot, From: "source-a"}, source: "source-a", target: "target-b", want: true},
		{name: "root gap does not apply to another source", gap: toolscontract.Gap{Scope: analysiscontract.GapScopeRoot, From: "source-a"}, source: "source-b", target: "target-a"},
		{name: "unknown scope requires both endpoints", gap: toolscontract.Gap{From: "source-a", To: "target-a"}, source: "source-a", target: "target-a", want: true},
		{name: "unknown scope with one endpoint remains unassigned", gap: toolscontract.Gap{From: "source-a"}, source: "source-a", target: "target-a"},
		{name: "unknown scope without endpoints remains unassigned", gap: toolscontract.Gap{}, source: "source-a", target: "target-a"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := gapAppliesToPair(test.gap, test.source, test.target, context); got != test.want {
				t.Fatalf("gapAppliesToPair() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestBranchRootGapRequiresMatchingCandidateBoundary(t *testing.T) {
	gap := toolscontract.Gap{
		Scope: analysiscontract.GapScopeRoot, From: "source-a",
		PrefixNodeIDs: []string{"source-a", "branch-a", "middle"},
	}
	boundaries := []toolscontract.PotentialPath{{
		PrefixNodes:       []string{"source-a", "branch-a", "middle", "boundary"},
		CandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "target-a"}},
	}}
	context := pairGapContext{sources: []string{"source-a"}, targets: []string{"target-a", "target-b"}, boundaries: boundaries}
	if !gapAppliesToPair(gap, "source-a", "target-a", context) {
		t.Fatal("branch gap was not assigned to its candidate target")
	}
	if gapAppliesToPair(gap, "source-a", "target-b", context) {
		t.Fatal("branch gap was assigned to a different target")
	}
	context.boundaries = nil
	if gapAppliesToPair(gap, "source-a", "target-a", context) {
		t.Fatal("unmatched branch gap was assigned without candidate evidence")
	}
}

// TestPairResultsKeepsQueryGapsUnassigned prevents query-wide uncertainty from tainting unrelated pairs.
func TestPairResultsKeepsQueryGapsUnassigned(t *testing.T) {
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{{
			ID: "query-gap", Code: "incomplete_analysis", Scope: analysiscontract.GapScopeQuery,
		}},
		},
	}
	pairs := pairResults(
		[]string{"source-a", "source-b"},
		[]string{"target-a", "target-b"},
		map[string]bool{"source-a": true, "source-b": true, "target-a": true, "target-b": true},
		result,
	)
	if len(pairs) != 4 {
		t.Fatalf("pair count = %d, want 4", len(pairs))
	}
	for _, pair := range pairs {
		if len(pair.GapIDs) != 0 || pair.State != toolscontract.FlowPairNoPath {
			t.Errorf("query-level gap changed pair %+v", pair)
		}
	}
	if len(result.Gaps) != 1 || result.Gaps[0].ID != "query-gap" {
		t.Fatalf("query-level gap was discarded: %+v", result.Gaps)
	}
}

// TestPairResultsScopesQueryGapToSinglePair keeps query-local parser uncertainty on its sole endpoint pair.
func TestPairResultsScopesQueryGapToSinglePair(t *testing.T) {
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{{
			ID: "query-gap", Code: analysiscontract.GapAccessValueFlowUnproven, Scope: analysiscontract.GapScopeQuery,
		}},
		},
	}
	pairs := pairResults([]string{"source"}, []string{"target"}, map[string]bool{"source": true, "target": true}, result)
	if len(pairs) != 1 || pairs[0].State != toolscontract.FlowPairIncomplete || len(pairs[0].GapIDs) != 1 || pairs[0].GapIDs[0] != "query-gap" {
		t.Fatalf("single-pair query gap = %+v", pairs)
	}
}

// TestPairResultsKeepsScopeGapsAtQueryLevelForFoundPaths keeps root/query
// losses visible without turning them into pair gaps after a concrete path exists.
func TestPairResultsKeepsScopeGapsAtQueryLevelForFoundPaths(t *testing.T) {
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{ID: "path", NodeIDs: []string{"source", "via", "target"}}},
			Gaps: []toolscontract.Gap{
				{ID: "unrelated-root-gap", Code: "value_definition_missing", Scope: analysiscontract.GapScopeRoot,
					From: "source", BreakpointNodeID: "other", PrefixNodeIDs: []string{"source", "other"}},
				{ID: "query-gap", Code: "candidate_discovery_incomplete", Scope: analysiscontract.GapScopeQuery},
				{ID: "root-gap", Code: "slot_conflict", Scope: analysiscontract.GapScopeRoot,
					From: "source", BreakpointNodeID: "via", PrefixNodeIDs: []string{"source", "via"}},
				{ID: "pair-gap", Code: "callsite_conflict", Scope: analysiscontract.GapScopePair, From: "source", To: "target"},
			},
		},
	}
	pairs := pairResults([]string{"source"}, []string{"target"}, map[string]bool{"source": true, "target": true}, result)
	if len(pairs) != 1 || pairs[0].State != toolscontract.FlowPairFound || len(pairs[0].GapIDs) != 1 || pairs[0].GapIDs[0] != "pair-gap" {
		t.Fatalf("found path pair = %+v, want only explicit pair-scoped gaps", pairs)
	}
	if len(result.Gaps) != 4 {
		t.Fatalf("query evidence gaps = %+v, want all original losses preserved", result.Gaps)
	}
}
