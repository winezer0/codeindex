package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIncomingCandidateBatchRetainsEveryTarget prevents order-dependent losses in reverse frontiers.
func TestIncomingCandidateBatchRetainsEveryTarget(t *testing.T) {
	for _, targets := range [][]string{{"first", "second"}, {"second", "first"}} {
		t.Run(targets[0], func(t *testing.T) {
			supports := []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchCodeUnit, Reason: basetypes.ResolverReasonUnresolvedTarget}}
			edge := &basetypes.Edge{From: "caller", To: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "callback"}).ToNodeID(), Kind: basetypes.EdgeCalls,
				Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: targets[0], Supports: supports}, {CandidateID: targets[1], Supports: supports}}}}
			wanted := map[string]struct{}{"first": {}, "second": {}}
			policy := Policy{IncludePotentialCandidates: true}
			result := collectIncomingCandidates(t.Context(), []*basetypes.Edge{edge}, wanted, 2, policy)
			require.Equal(t, map[string][]incomingCandidateProjection{
				"first": {{edge: edge, id: "first"}}, "second": {{edge: edge, id: "second"}},
			}, result)
			require.Empty(t, collectIncomingCandidates(t.Context(), []*basetypes.Edge{edge}, wanted, 1, policy))
		})
	}
}

// TestRawCallbackSourceRetainsBoundaryGap covers raw value seeds in both traversal directions.
func TestRawCallbackSourceRetainsBoundaryGap(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		edge := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "value", To: "unknown", Meta: map[string]any{basetypes.MetaRefContext: basetypes.RefContextCallback}}
		filtered, gaps := filterTaintBindingEdgesWithEvidence(pathState{}, []*basetypes.Edge{edge}, reverse, Policy{}, false)
		require.Empty(t, filtered)
		require.Equal(t, []bindingGap{{Code: basetypes.GapCallbackContextUnsupported, Edge: edge}}, gaps)
	}
}
