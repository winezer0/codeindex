package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGoMemorySemanticsRevisionRejectsPreviousGraphs prevents reuse of facts with stale field and alias semantics.
func TestGoMemorySemanticsRevisionRejectsPreviousGraphs(t *testing.T) {
	require.Equal(t, 128, currentMetadata().ParserContractRevision)
	require.Equal(t, 103, currentMetadata().ExtractorRevisions["go"])

	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 102
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
