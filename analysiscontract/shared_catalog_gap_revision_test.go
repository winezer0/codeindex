package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSharedCatalogGapRevisionInvalidatesPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ParserContractRevision = 131
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}
