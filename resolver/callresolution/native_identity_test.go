package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestStructuredNativeCandidateFacts requires exclusions to use known structured facts rather than reverse-decoding an opaque ID.
func TestStructuredNativeCandidateFacts(t *testing.T) {
	for _, tc := range []struct {
		name              string
		targetLanguage    string
		relation          basetypes.EdgeKind
		candidateLanguage string
		callerKnown       bool
		want              string
	}{
		{"virtual_target_language", basetypes.LanguageGo, basetypes.EdgeCalls, basetypes.LanguagePython, false, basetypes.CandidateExclusionLanguageConflict},
		{"virtual_target_go_constructor", basetypes.LanguageGo, basetypes.EdgeInstantiates, basetypes.LanguageGo, false, basetypes.CandidateExclusionRelationKindConflict},
		{"materialized_caller_control", basetypes.LanguageGo, basetypes.EdgeCalls, basetypes.LanguagePython, true, basetypes.CandidateExclusionLanguageConflict},
		{"unknown_language_control", "", basetypes.EdgeCalls, basetypes.LanguagePython, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, FilePath: "main.go", ScopeID: "scope"}
			caller.InitNodeID()
			target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target", Language: tc.targetLanguage, ScopeID: "scope"}
			target.ID = target.NativeNodeID()
			edge := &basetypes.Edge{From: caller.ID, To: target.ID, UnresolvedTarget: &target, Kind: tc.relation, CallBoundaryKind: basetypes.CallBoundaryCode}
			if err := edge.ValidateUnresolvedTarget(); err != nil {
				t.Fatal(err)
			}
			candidate := &basetypes.Node{Kind: basetypes.KindFunction, Name: "target", Language: tc.candidateLanguage, FilePath: "target", ScopeID: "scope"}
			candidate.InitNodeID()
			var owner *basetypes.Node
			if tc.callerKnown {
				owner = caller
			}
			got, excluded := CandidateIdentityConflict(edge, owner, candidate)
			if excluded != (tc.want != "") || got.Reason != tc.want {
				t.Fatalf("structured language=%q excluded=%t reason=%q, want=%q", target.Language, excluded, got.Reason, tc.want)
			}
		})
	}
}

// TestNativeCandidateLanguagePrecedence gives source facts priority over target hints.
func TestNativeCandidateLanguagePrecedence(t *testing.T) {
	for _, test := range []struct {
		name                              string
		caller, source, target, candidate string
		want                              bool
	}{
		{"caller before virtual source", basetypes.LanguageGo, basetypes.LanguagePython, basetypes.LanguagePython, basetypes.LanguageGo, false},
		{"virtual source before target", "", basetypes.LanguageGo, basetypes.LanguagePython, basetypes.LanguagePython, true},
		{"unknown facts stay unknown", "", "", "", basetypes.LanguagePython, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Caller", Language: test.source}
			source.ID = source.NativeNodeID()
			edge := &basetypes.Edge{From: source.ID, UnresolvedSource: source.Clone(), Kind: basetypes.EdgeCalls, CallBoundaryKind: basetypes.CallBoundaryCode}
			edge.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", Language: test.target})
			candidate := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", Language: test.candidate}
			candidate.InitNodeID()
			exclusion, rejected := CandidateIdentityConflict(edge, &basetypes.Node{Language: test.caller}, candidate)
			if rejected != test.want {
				t.Fatalf("exclusion=%+v rejected=%t want=%t", exclusion, rejected, test.want)
			}
		})
	}
}
