package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNamedReturnsRejectPriorGraphs prevents reuse of indexes without implicit result declaration facts.
func TestNamedReturnsRejectPriorGraphs(t *testing.T) {
	for _, field := range []string{"parser", "go"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 55
			} else {
				previous.ExtractorRevisions[field] = 63
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
