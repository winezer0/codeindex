package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRealProjectRevisionRejectsIncompleteFacts invalidates graphs predating real-project extraction fixes.
func TestRealProjectRevisionRejectsIncompleteFacts(t *testing.T) {
	for _, field := range []string{"parser", "c", "cpp", "php"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 47
			} else {
				previous.ExtractorRevisions[field]--
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
