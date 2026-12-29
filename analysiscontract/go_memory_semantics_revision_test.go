package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGoMemorySemanticsRevisionRejectsPreviousGraphs prevents reuse of facts with stale field and alias semantics.
func TestGoMemorySemanticsRevisionRejectsPreviousGraphs(t *testing.T) {
	require.GreaterOrEqual(t, currentMetadata().ParserContractRevision, 140)
	require.Equal(t, 115, currentMetadata().ExtractorRevisions["go"])

	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 107
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

// TestStdGlobalIdentityRejectsPreviousGraphs invalidates shared parser-owned endpoints lacking qualified names.
func TestStdGlobalIdentityRejectsPreviousGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ParserContractRevision = 129
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
