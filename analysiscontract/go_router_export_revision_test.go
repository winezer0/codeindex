package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGoRouterExportRejectsPriorGraphs invalidates graphs containing file-owned router exports.
func TestGoRouterExportRejectsPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 100
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
