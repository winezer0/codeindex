package chaindedup

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRenamedPolicyContract checks public values without keeping aliases for old names.
func TestRenamedPolicyContract(t *testing.T) {
	for _, policy := range []selectionPolicy{
		policySemantic, policyCovered,
		policyExact, policyFunctionFlow,
	} {
		t.Run(string(policy), func(t *testing.T) { require.True(t, policy.Valid()) })
	}
	for _, policy := range []selectionPolicy{"", "all", "best", "strict", "conservative", "unknown", "highest_confidence", "node_edge_dedup"} {
		t.Run("reject/"+string(policy), func(t *testing.T) {
			require.False(t, policy.Valid())
			_, err := retainIndexes(nil, policy)
			require.ErrorIs(t, err, ErrUnsupportedPolicy)
		})
	}
}
