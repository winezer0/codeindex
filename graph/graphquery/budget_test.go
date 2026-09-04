package graphquery

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBudgetWithDefaults verifies explicit limits win over shared defaults.
func TestBudgetWithDefaults(t *testing.T) {
	defaults := Budget{MaxNodes: 1, MaxEdges: 2, MaxDepth: 3, MaxPaths: 4, MaxStates: 5, MaxFanout: 6, MaxCandidates: 7}
	actual := (Budget{MaxEdges: 20, MaxPaths: 40}).WithDefaults(defaults)
	require.Equal(t, Budget{MaxNodes: 1, MaxEdges: 20, MaxDepth: 3, MaxPaths: 40, MaxStates: 5, MaxFanout: 6, MaxCandidates: 7}, actual)
}
