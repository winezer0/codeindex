package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSourceCoordinateContractRevisionRejectsPreviousGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ParserContractRevision = ParserContractRevision - 1
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)), "graphs persisted with non-byte semantic source columns must be rebuilt")
}
