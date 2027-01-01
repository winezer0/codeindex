package resolution

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateWriterRejectsIdentityConflicts covers direct decisions bypassing ordinary annotation adapters.
func TestCandidateWriterRejectsIdentityConflicts(t *testing.T) {
	for _, previous := range []bool{false, true} {
		t.Run(map[bool]string{false: "incoming", true: "retained"}[previous], func(t *testing.T) {
			caller := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageJavaScript}
			caller.InitNodeID()
			good := &basetypes.Node{Name: "closure@3", Kind: basetypes.KindClosure, Language: basetypes.LanguageJavaScript}
			good.InitNodeID()
			bad := &basetypes.Node{Name: "closure@3", Kind: basetypes.KindClosure, Language: basetypes.LanguageGo}
			bad.InitNodeID()
			target := basetypes.ToNode{NodeKind: basetypes.KindClosure, Name: "closure@3", Language: basetypes.LanguageJavaScript}
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, CallBoundaryKind: basetypes.CallBoundaryCode}
			edge.SetTarget(target)
			inputs := []Candidate{{Node: good}, {Node: bad}}
			if previous {
				edge.Meta = map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: bad.ID, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}}}}
			}
			for range 2 {
				decision := BoundedCandidateDecision(inputs, 10, basetypes.EvidenceLexicalScope, basetypes.OriginASTInferred, basetypes.ResolverReasonUnresolvedTarget)
				decision.Apply(edge)
				require.Equal(t, []string{good.ID}, ExistingCandidateIDs(edge))
				require.True(t, edge.HasUnresolvedTarget())
				exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
				require.NoError(t, err)
				require.Equal(t, []basetypes.CandidateExclusion{{CandidateID: bad.ID, Reason: basetypes.CandidateExclusionLanguageConflict, Evidence: basetypes.EvidenceTypeInference}}, exclusions)
			}
			edge.CallBoundaryKind = basetypes.CallBoundaryNative
			decision := BoundedCandidateDecision(inputs, 10, basetypes.EvidenceRuntimeEnvironment, basetypes.OriginASTInferred, basetypes.ResolverReasonUnresolvedTarget)
			decision.AllowExpansion = true
			decision.Apply(edge)
			require.ElementsMatch(t, []string{good.ID, bad.ID}, ExistingCandidateIDs(edge), "historical exclusions are not a permanent blacklist after current boundary facts change")
		})
	}
}
