package policy

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestBudgetWithDefaults verifies explicit limits win over shared defaults.
func TestBudgetWithDefaults(t *testing.T) {
	defaults := Budget{MaxNodes: 1, MaxEdges: 2, MaxDepth: 3, MaxPaths: 4, MaxStates: 5, MaxFanout: 6, MaxCandidates: 7, MaxNodeOccurrences: 2}
	actual := (Budget{MaxEdges: 20, MaxPaths: 40}).WithDefaults(defaults)
	require.Equal(t, Budget{MaxNodes: 1, MaxEdges: 20, MaxDepth: 3, MaxPaths: 40, MaxStates: 5, MaxFanout: 6, MaxCandidates: 7, MaxNodeOccurrences: 2}, actual)
}

// TestNormalizeNodeOccurrences applies shared defaults to call and taint queries.
func TestNormalizeNodeOccurrences(t *testing.T) {
	for _, limit := range []int{-1, 0, 1, 3} {
		want := limit
		if want <= 0 {
			want = DefaultMaxNodeOccurrences
		}
		for _, profile := range []basetypes.FlowProfile{basetypes.FlowCall, basetypes.FlowTaint} {
			require.Equal(t, want, Normalize(Policy{Profile: profile, Budget: Budget{MaxNodeOccurrences: limit}}).Budget.MaxNodeOccurrences)
		}
	}
}
