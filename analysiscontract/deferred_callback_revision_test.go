package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeferredCallbackRevisionRejectsPreviousGraph(t *testing.T) {
	for _, revision := range []int{105, 109, 110} {
		previous := currentMetadata()
		previous.ResolverRuleRevision = revision
		wire, err := json.Marshal(previous)
		require.NoError(t, err)
		require.True(t, ContractStale(string(wire)))
	}
}

// TestParserCallableEndpointRevisionRejectsPreviousGraph invalidates old homonym bindings.
func TestParserCallableEndpointRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ParserContractRevision = 115
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}
