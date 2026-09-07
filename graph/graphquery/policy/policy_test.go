package policy_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestForProfile verifies call profiles include the canonical execution edges.
func TestForProfile(t *testing.T) {
	selection := policy.ForProfile(basetypes.FlowCall)
	require.Contains(t, selection.AllowedKinds, basetypes.EdgeRouteToHandler)
	require.True(t, selection.IncludeRouteHandlers)
	require.True(t, selection.IncludeMethodDispatch)
}

// TestNormalizeKeepsProfileProjectionKinds verifies explicit edge filters do not sever profile projection bridges.
func TestNormalizeKeepsProfileProjectionKinds(t *testing.T) {
	normalized := policy.Normalize(policy.Policy{
		Profile:      basetypes.FlowGraph,
		AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	require.Equal(t, []basetypes.EdgeKind{
		basetypes.EdgeCalls,
		basetypes.EdgeRouteToHandler,
		basetypes.EdgeMethodDispatchTo,
	}, normalized.AllowedKinds)
}

// TestNormalizePersistedOnlyExcludesProfileProjections verifies persisted-only queries remain strict.
func TestNormalizePersistedOnlyExcludesProfileProjections(t *testing.T) {
	normalized := policy.Normalize(policy.Policy{
		Profile:      basetypes.FlowGraph,
		Projection:   policy.ProjectionPersistedOnly,
		AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	require.Equal(t, []basetypes.EdgeKind{basetypes.EdgeCalls}, normalized.AllowedKinds)
	require.False(t, normalized.IncludeRouteHandlers)
	require.False(t, normalized.IncludeMethodDispatch)
}
