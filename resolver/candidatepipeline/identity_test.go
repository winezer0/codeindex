package candidatepipeline

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestFilterIdentityBeforeLimit prevents impossible foreign matches from exhausting a valid source candidate's capacity.
func TestFilterIdentityBeforeLimit(t *testing.T) {
	caller := basetypes.ToNode{NodeKind: basetypes.KindClosure, Name: "caller", Language: basetypes.LanguageJavaScript}
	caller.ID = caller.NativeNodeID()
	good := &basetypes.Node{ID: "good", Kind: basetypes.KindClosure, Language: basetypes.LanguageJavaScript}
	bad := &basetypes.Node{ID: "bad", Kind: basetypes.KindClosure, Language: basetypes.LanguageGo}
	result := Filter(Input{Edge: &basetypes.Edge{From: caller.ID, UnresolvedSource: caller.Clone(), Kind: basetypes.EdgeCalls, CallBoundaryKind: basetypes.CallBoundaryCode}, Candidates: []*basetypes.Node{bad, good}, Limit: 1})
	require.False(t, result.Truncated)
	require.Equal(t, []*basetypes.Node{good}, result.Retained)
	require.Equal(t, []Outcome{{Candidate: bad, Reason: basetypes.CandidateExclusionLanguageConflict, ExclusionReason: basetypes.CandidateExclusionLanguageConflict, Evidence: basetypes.EvidenceTypeInference}}, result.Rejected)
	result = Filter(Input{Edge: &basetypes.Edge{From: caller.ID, UnresolvedSource: caller.Clone(), Kind: basetypes.EdgeCalls, CallBoundaryKind: basetypes.CallBoundaryNative}, Candidates: []*basetypes.Node{bad, good}, Limit: 1})
	require.True(t, result.Truncated, "native boundary retains foreign hypotheses and still respects the original bound")
	require.Empty(t, result.Retained)
}
