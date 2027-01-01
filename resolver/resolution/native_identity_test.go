package resolution

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestNativeCandidateDecisionPreservesResolvedState protects exact native decisions from weaker candidates.
func TestNativeCandidateDecisionPreservesResolvedState(t *testing.T) {
	for _, state := range []basetypes.ResolutionState{basetypes.ResolutionResolved, basetypes.ResolutionExternal} {
		t.Run(basetypes.ResolutionStateName(state), func(t *testing.T) {
			target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", ScopeID: "scope"}
			target.InitNodeID()
			edge := &basetypes.Edge{To: target.ID, Kind: basetypes.EdgeCalls, ResolutionState: state, Origin: basetypes.OriginLSPResolved}
			before := *edge
			decision := CandidateDecision(nil, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, basetypes.ResolverReasonUnresolvedTarget)
			require.Equal(t, ApplyResult{}, decision.Apply(edge))
			require.Equal(t, before, *edge)
		})
	}
}

// TestNativeCandidateDecisionDoesNotInventRetainedFacts preserves unknown candidates instead of decoding their IDs.
func TestNativeCandidateDecisionDoesNotInventRetainedFacts(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", Language: basetypes.LanguageGo}
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, CallBoundaryKind: basetypes.CallBoundaryCode}
	edge.SetTarget(target)
	previous := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Previous", Language: basetypes.LanguagePython}
	previous.InitNodeID()
	edge.Meta = map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: previous.ID,
		Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}}}}
	_, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	require.NoError(t, err)
	current := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Current", Language: basetypes.LanguageGo}
	current.InitNodeID()
	decision := CandidateDecision([]Candidate{{Node: current}}, basetypes.EvidenceHeuristic, basetypes.OriginTextMatched, basetypes.ResolverReasonUnresolvedTarget)
	require.True(t, decision.Apply(edge).CandidateConflict)
	require.Equal(t, []string{previous.ID}, ExistingCandidateIDs(edge))
	require.True(t, edge.HasUnresolvedTarget())
}
