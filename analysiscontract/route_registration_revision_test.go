package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRouteRegistrationsRejectPriorGraphs prevents reuse of collapsed registration identities.
func TestRouteRegistrationsRejectPriorGraphs(t *testing.T) {
	for _, field := range []string{"parser", "javascript"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 63
			} else {
				previous.ExtractorRevisions[field] = 22
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
