package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestForwardedReturnsRejectPriorGraphs prevents scalar-slot facts from being reused after forwarding separation.
func TestForwardedReturnsRejectPriorGraphs(t *testing.T) {
	for _, field := range []string{"parser", "go"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 59
			} else {
				previous.ExtractorRevisions[field] = 65
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
