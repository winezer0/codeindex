package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNativeRetargetRevisionRejectsStaleState invalidates graphs before native retarget state synchronization.
func TestNativeRetargetRevisionRejectsStaleState(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 156
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
