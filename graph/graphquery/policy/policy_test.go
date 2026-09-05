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
