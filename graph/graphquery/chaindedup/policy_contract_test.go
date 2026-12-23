package chaindedup

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRenamedPolicyContract checks public values without keeping aliases for old names.
func TestRenamedPolicyContract(t *testing.T) {
	for _, policy := range []RetentionPolicy{
		RetentionSemanticDedup, RetentionHighestConfidence, RetentionCoveredPathDedup,
		RetentionNodeEdgeDedup, RetentionExactChainDedup, RetentionFunctionFlowDedup,
	} {
		t.Run(string(policy), func(t *testing.T) { require.True(t, policy.Valid()) })
	}
	for _, policy := range []RetentionPolicy{"", "all", "best", "strict", "conservative", "unknown"} {
		t.Run("reject/"+string(policy), func(t *testing.T) {
			require.False(t, policy.Valid())
			_, err := Retain(nil, policy)
			require.ErrorIs(t, err, ErrUnsupportedPolicy)
		})
	}
}
