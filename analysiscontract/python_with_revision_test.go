package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPythonWithRevisionRejectsPreviousGraph invalidates indexes missing context bindings.
func TestPythonWithRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["python"] = 70
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}
