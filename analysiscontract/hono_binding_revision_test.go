package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestHonoBindingsRejectPriorGraphs prevents reuse of pre-lexical Hono registrations.
func TestHonoBindingsRejectPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["javascript"] = 23
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
