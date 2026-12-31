package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCallbackProjectionBoundary rejects flags without explicit argument or return ownership.
func TestCallbackProjectionBoundary(t *testing.T) {
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeCaptures, basetypes.EdgeCalls} {
		t.Run(string(kind), func(t *testing.T) {
			edge := &basetypes.Edge{Kind: kind, Meta: map[string]any{
				basetypes.MetaQueryCallbackContext: true, basetypes.MetaQueryCandidateBranch: true,
				basetypes.MetaCallableParameterCandidate: true,
			}}
			require.Equal(t, kind == basetypes.EdgeArgOf || kind == basetypes.EdgeReturnsTo, validCallbackProjection(edge))
			for _, key := range []string{basetypes.MetaQueryCallbackContext, basetypes.MetaQueryCandidateBranch, basetypes.MetaCallableParameterCandidate} {
				edge.Meta[key] = false
				require.False(t, validCallbackProjection(edge))
				edge.Meta[key] = true
			}
		})
	}
	require.False(t, validCallbackProjection(nil))
}

// TestAsyncBoundaryBothDirections retains an incomplete diagnostic before reverse binding filters.
func TestAsyncBoundaryBothDirections(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, kind := range []basetypes.EdgeKind{basetypes.EdgeSpawns, basetypes.EdgeCalls, basetypes.EdgeArgOf} {
			edge := &basetypes.Edge{From: "source", To: "target", Kind: kind, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}}
			filtered, gaps := filterTaintBindingEdgesWithEvidence(pathState{}, []*basetypes.Edge{edge}, reverse, Policy{}, false)
			require.Empty(t, filtered)
			require.Equal(t, []bindingGap{{Code: gapAsyncContextUnsupported, Edge: edge}}, gaps)
		}
	}
}
