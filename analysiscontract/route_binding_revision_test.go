package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRouteBindingRevisionRejectsDuplicatedProviderGraphs invalidates pre-fix route relations.
func TestRouteBindingRevisionRejectsDuplicatedProviderGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 137
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
