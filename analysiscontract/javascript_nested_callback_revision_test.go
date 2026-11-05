package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestJavaScriptNestedCallbackRevisionRejectsPreviousGraph protects stored flow facts.
func TestJavaScriptNestedCallbackRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["javascript"] = 42
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}
