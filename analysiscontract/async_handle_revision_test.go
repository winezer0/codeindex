package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAsyncHandleRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 104
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}
