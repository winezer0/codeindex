package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGoMemorySemanticsRevisionRejectsPreviousGraphs prevents reuse of facts with stale field and alias semantics.
func TestGoMemorySemanticsRevisionRejectsPreviousGraphs(t *testing.T) {
	require.Equal(t, 129, currentMetadata().ParserContractRevision)
	require.Equal(t, 106, currentMetadata().ExtractorRevisions["go"])

	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 105
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
