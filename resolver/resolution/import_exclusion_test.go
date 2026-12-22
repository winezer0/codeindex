package resolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestImportExclusionRequiresExplicitProof distinguishes package contradictions from historical advisory diagnostics.
func TestImportExclusionRequiresExplicitProof(t *testing.T) {
	for _, test := range []struct {
		name, reason string
		evidence     basetypes.ResolutionEvidence
		excluded     bool
	}{
		{"proven package conflict", basetypes.CandidateExclusionPackagePathConflict, basetypes.EvidenceExplicitImport, true},
		{"unproven package diagnostic", basetypes.CandidateExclusionPackagePathConflict, basetypes.EvidenceHeuristic, false},
		{"source callable diagnostic", basetypes.CandidateExclusionNameConflict, 0, false},
		{"proven language conflict", basetypes.CandidateExclusionLanguageConflict, basetypes.EvidenceTypeInference, true},
		{"unproven language diagnostic", basetypes.CandidateExclusionLanguageConflict, basetypes.EvidenceHeuristic, false},
		{"proven relation kind conflict", basetypes.CandidateExclusionRelationKindConflict, basetypes.EvidenceTypeInference, true},
		{"unproven relation kind diagnostic", basetypes.CandidateExclusionRelationKindConflict, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{ID: "target", Kind: basetypes.KindMethod}
			edge := &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "Next", Language: basetypes.LanguageGo}.ToNodeID(), Meta: map[string]any{
				basetypes.MetaCandidateExclusions: []basetypes.CandidateExclusion{{CandidateID: node.ID, Reason: test.reason, Evidence: test.evidence}},
			}}
			decision := CandidateDecision([]Candidate{{Node: node}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, basetypes.ResolverReasonAmbiguousFallback)
			decision.Exclusions = []basetypes.CandidateExclusion{{CandidateID: node.ID, Reason: test.reason, Evidence: test.evidence}}
			decision.Apply(edge)
			ids := ExistingCandidateIDs(edge)
			if test.excluded {
				if len(ids) != 0 {
					t.Fatalf("excluded target remains: %v", ids)
				}
				updated := CandidateDecision([]Candidate{{Node: node}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, basetypes.ResolverReasonAmbiguousFallback)
				updated.Apply(edge)
				if ids := ExistingCandidateIDs(edge); len(ids) != 1 || ids[0] != node.ID {
					t.Fatalf("historical diagnostic became a permanent blacklist: %v", ids)
				}
				return
			}
			if len(ids) != 1 || ids[0] != node.ID {
				t.Fatalf("unknown target lost: %v", ids)
			}
		})
	}
}
