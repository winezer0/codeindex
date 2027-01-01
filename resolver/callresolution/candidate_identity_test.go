package callresolution

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestCandidateIdentityConflict preserves unknowns and native interoperability while rejecting contradictions.
func TestCandidateIdentityConflict(t *testing.T) {
	for _, test := range []struct {
		name, source, target, reason string
		relation                     basetypes.EdgeKind
		kind                         basetypes.NodeKind
	}{
		{"python Go", basetypes.LanguagePython, basetypes.LanguageGo, basetypes.CandidateExclusionLanguageConflict, basetypes.EdgeCalls, basetypes.KindFunction},
		{"javascript Go", basetypes.LanguageJavaScript, basetypes.LanguageGo, basetypes.CandidateExclusionLanguageConflict, basetypes.EdgeCalls, basetypes.KindClosure},
		{"Go initialization", basetypes.LanguageGo, basetypes.LanguageGo, basetypes.CandidateExclusionRelationKindConflict, basetypes.EdgeInstantiates, basetypes.KindMethod},
		{"Go type", basetypes.LanguageGo, basetypes.LanguageGo, "", basetypes.EdgeInstantiates, basetypes.KindType},
		{"unknown source", "", basetypes.LanguageGo, "", basetypes.EdgeCalls, basetypes.KindFunction},
		{"unknown target", basetypes.LanguageGo, "", "", basetypes.EdgeCalls, basetypes.KindFunction},
		{"ECMAScript", basetypes.LanguageTypeScript, basetypes.LanguageJavaScript, "", basetypes.EdgeCalls, basetypes.KindFunction},
		{"JVM", basetypes.LanguageKotlin, basetypes.LanguageJava, "", basetypes.EdgeCalls, basetypes.KindMethod},
		{"C interop", basetypes.LanguageCpp, basetypes.LanguageC, "", basetypes.EdgeCalls, basetypes.KindFunction},
		{"noncall boundary", basetypes.LanguagePython, basetypes.LanguageGo, "", basetypes.EdgeReferences, basetypes.KindFunction},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: test.source}
			source.ID = source.NativeNodeID()
			edge := &basetypes.Edge{From: source.ID, UnresolvedSource: source.Clone(), Kind: test.relation, CallBoundaryKind: basetypes.CallBoundaryCode}
			candidate := &basetypes.Node{ID: "target", Kind: test.kind, Language: test.target}
			got, rejected := CandidateIdentityConflict(edge, nil, candidate)
			require.Equal(t, test.reason != "", rejected)
			if rejected {
				require.Equal(t, basetypes.CandidateExclusion{CandidateID: candidate.ID, Reason: test.reason, Evidence: basetypes.EvidenceTypeInference}, got)
			} else {
				require.Equal(t, basetypes.CandidateExclusion{}, got)
			}
		})
	}
	_, rejected := CandidateIdentityConflict(nil, nil, nil)
	require.False(t, rejected)
}

// TestCandidateIdentityExplicitBoundary preserves declared cross-runtime relations without confirming them.
func TestCandidateIdentityExplicitBoundary(t *testing.T) {
	for _, boundary := range []basetypes.CallBoundaryKind{basetypes.CallBoundaryNative, basetypes.CallBoundaryRPC, basetypes.CallBoundaryHTTP} {
		t.Run(strconv.Itoa(int(boundary)), func(t *testing.T) {
			edge := &basetypes.Edge{From: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguagePython}).ToNodeID(), Kind: basetypes.EdgeCalls, CallBoundaryKind: boundary}
			candidate := &basetypes.Node{Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
			_, rejected := CandidateIdentityConflict(edge, &basetypes.Node{Language: basetypes.LanguagePython}, candidate)
			require.False(t, rejected)
			require.Empty(t, edge.To)
		})
	}
}
