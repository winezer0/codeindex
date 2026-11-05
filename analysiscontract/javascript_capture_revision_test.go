package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJavaScriptCaptureRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["javascript"] = 41
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}
