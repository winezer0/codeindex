package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateIdentityConflicts covers impossible targets observed in the Enola audit.
func TestCandidateIdentityConflicts(t *testing.T) {
	for _, test := range []struct {
		name, language, targetLanguage string
		relation                       basetypes.EdgeKind
		kind                           basetypes.NodeKind
		conflict                       bool
	}{
		{"python cannot call unrelated Go function", basetypes.LanguagePython, basetypes.LanguageGo, basetypes.EdgeCalls, basetypes.KindFunction, true},
		{"javascript cannot call unrelated Go closure", basetypes.LanguageJavaScript, basetypes.LanguageGo, basetypes.EdgeCalls, basetypes.KindClosure, true},
		{"Go literal cannot instantiate a method", basetypes.LanguageGo, basetypes.LanguageGo, basetypes.EdgeInstantiates, basetypes.KindMethod, true},
		{"Go literal retains its type", basetypes.LanguageGo, basetypes.LanguageGo, basetypes.EdgeInstantiates, basetypes.KindType, false},
		{"javascript and typescript interoperate", basetypes.LanguageJavaScript, basetypes.LanguageTypeScript, basetypes.EdgeCalls, basetypes.KindFunction, false},
		{"C and C++ interoperate", basetypes.LanguageC, basetypes.LanguageCpp, basetypes.EdgeCalls, basetypes.KindFunction, false},
		{"unknown language stays conservative", basetypes.LanguagePython, "", basetypes.EdgeCalls, basetypes.KindFunction, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: test.language}
			candidate := &basetypes.Node{ID: "candidate", Kind: test.kind, Language: test.targetLanguage}
			edge := &basetypes.Edge{From: caller.ID, Kind: test.relation, To: basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Target", Language: test.language}.ToNodeID()}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller, candidate.ID: candidate}}
			_, conflict := callCandidateConflict(ctx, edge, candidate)
			require.Equal(t, test.conflict, conflict)
		})
	}
}

// TestCandidateIdentityClearsRetainedConflicts prevents a later weak pass from reviving a proven wrong target.
func TestCandidateIdentityClearsRetainedConflicts(t *testing.T) {
	for _, relation := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeInstantiates} {
		t.Run(string(relation), func(t *testing.T) {
			language := basetypes.LanguagePython
			if relation == basetypes.EdgeInstantiates {
				language = basetypes.LanguageGo
			}
			caller := &basetypes.Node{ID: "caller", Language: language}
			wrong := &basetypes.Node{ID: "wrong", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo}
			unknown := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Target", Language: language}.ToNodeID()
			edge := &basetypes.Edge{From: caller.ID, To: unknown, Kind: relation, Origin: basetypes.OriginTextMatched,
				Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: wrong.ID, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchImportPath, Reason: basetypes.ResolverReasonImportedExternalUnresolved, ResolutionEvidence: basetypes.EvidenceExplicitImport}}}}}}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller, wrong.ID: wrong}}
			annotateCandidateEvidence(ctx, edge, nil, basetypes.CandidateMatchName, basetypes.ResolverReasonByNameRequiresCodeUnit, "", "Target")
			require.Empty(t, resolution.ExistingCandidateIDs(edge))
			require.Equal(t, unknown, edge.To)
			annotateCandidateEvidence(ctx, edge, []*basetypes.Node{wrong}, basetypes.CandidateMatchName, basetypes.ResolverReasonByNameRequiresCodeUnit, "", "Target")
			require.Empty(t, resolution.ExistingCandidateIDs(edge))
		})
	}
}
