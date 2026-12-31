package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveAllCandidateOutcomeContract verifies final call states across language families.
func TestResolveAllCandidateOutcomeContract(t *testing.T) {
	languages := []string{basetypes.LanguageGo, basetypes.LanguagePython, basetypes.LanguageTypeScript}
	scenarios := []struct {
		name            string
		targetPackages  []string
		wantState       basetypes.ResolutionState
		wantCandidates  int
		wantTarget      string
		wantCandidateOK bool
	}{
		{name: "resolved same unit", targetPackages: []string{"app"}, wantState: basetypes.ResolutionResolved, wantTarget: "target_0"},
		{name: "single possible target", targetPackages: []string{"dependency"}, wantState: basetypes.ResolutionUnresolved, wantCandidates: 1, wantCandidateOK: true},
		{name: "multiple possible targets", targetPackages: []string{"dependency_a", "dependency_b"}, wantState: basetypes.ResolutionAmbiguous, wantCandidates: 2, wantCandidateOK: true},
		{name: "no possible target", wantState: basetypes.ResolutionUnresolved},
	}
	for _, language := range languages {
		for _, scenario := range scenarios {
			t.Run(language+"/"+scenario.name, func(t *testing.T) {
				store := newTestStore()
				caller := makeNode("caller", basetypes.KindFunction, "Caller", "app/main", "app")
				caller.Language = language
				nodes := []*basetypes.Node{caller}
				for index, packageName := range scenario.targetPackages {
					target := makeNode("target_"+string(rune('0'+index)), basetypes.KindFunction, "AuditTargetUnique", packageName+"/target", packageName)
					target.Language = language
					nodes = append(nodes, target)
				}
				edge := &basetypes.Edge{
					From:            caller.ID,
					To:              basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "AuditTargetUnique", Language: language, IsResolved: false}.InitToNodeID(),
					Kind:            basetypes.EdgeCalls,
					ResolutionState: basetypes.ResolutionUnresolved,
				}
				if err := store.AddBatchContext(context.Background(), nodes, []*basetypes.Edge{edge}); err != nil {
					t.Fatal(err)
				}
				mustResolveAll(t, New(store))
				got := findCallEdge(store, caller.ID)
				if got == nil || got.ResolutionState != scenario.wantState || len(resolution.ExistingCandidateIDs(got)) != scenario.wantCandidates {
					t.Fatalf("outcome = %#v, candidate IDs = %v", got, resolution.ExistingCandidateIDs(got))
				}
				if scenario.wantTarget != "" && got.To != scenario.wantTarget {
					t.Fatalf("target = %q, want %q", got.To, scenario.wantTarget)
				}
				candidateActive := got.Meta != nil && got.Meta[basetypes.MetaCandidateStatus] == basetypes.CandidateStatusActive
				if candidateActive != scenario.wantCandidateOK {
					t.Fatalf("candidate active = %t, want %t", candidateActive, scenario.wantCandidateOK)
				}
			})
		}
	}
}
