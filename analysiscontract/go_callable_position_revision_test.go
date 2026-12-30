package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGoCallablePositionRevisionRejectsPreviousGraphs rejects declarations without complete source extents.
func TestGoCallablePositionRevisionRejectsPreviousGraphs(t *testing.T) {
	require.Equal(t, 115, currentMetadata().ExtractorRevisions["go"])
	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 111
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
