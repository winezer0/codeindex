package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRustGenericRevisionRejectsIncompleteCalls requires rebuilding graphs missing turbofish calls.
func TestRustGenericRevisionRejectsIncompleteCalls(t *testing.T) {
	for _, field := range []string{"parser", "rust"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 46
			} else {
				previous.ExtractorRevisions[field] = 43
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
