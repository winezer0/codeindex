package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGenericThrowsRevisionRejectsIncompleteGraphs rejects graphs that could silently omit generic throws files.
func TestGenericThrowsRevisionRejectsIncompleteGraphs(t *testing.T) {
	for _, field := range []string{"parser", "java"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 44
			} else {
				previous.ExtractorRevisions[field] = 33
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
