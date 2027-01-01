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

// TestNativeAdmissionRevisionRejectsStaleState invalidates indexes built before strict native admission and structured candidate rules.
func TestNativeAdmissionRevisionRejectsStaleState(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*ContractMetadata)
	}{
		{"node admission", func(metadata *ContractMetadata) { metadata.ParserContractRevision = 154 }},
		{"candidate identity", func(metadata *ContractMetadata) { metadata.ResolverRuleRevision = 157 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			previous := currentMetadata()
			test.change(&previous)
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
		})
	}
	require.False(t, ContractStale(ContractSnapshot()))
}
