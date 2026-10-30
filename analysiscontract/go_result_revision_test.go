package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestParenthesizedResultsRejectPriorGraphs invalidates each grammar's prior result-binding contract.
func TestParenthesizedResultsRejectPriorGraphs(t *testing.T) {
	for language, revision := range map[string]int{
		"go": 62, "python": 52, "javascript": 16, "typescript": 103,
		"java": 35, "csharp": 39, "php": 38, "kotlin": 20,
		"rust": 45, "c": 7, "cpp": 27,
	} {
		t.Run(language, func(t *testing.T) {
			previous := currentMetadata()
			previous.ExtractorRevisions[language] = revision
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
