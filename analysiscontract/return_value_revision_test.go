package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestTransparentReturnValuesRejectPriorGraphs prevents reuse of pre-unwrapping syntax identities.
func TestTransparentReturnValuesRejectPriorGraphs(t *testing.T) {
	for language, revision := range map[string]int{
		"go": 64, "python": 53, "javascript": 17, "typescript": 104,
		"java": 36, "csharp": 40, "php": 39, "kotlin": 21,
		"rust": 46, "c": 8, "cpp": 28,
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
	t.Run("parser", func(t *testing.T) {
		previous := currentMetadata()
		previous.ParserContractRevision = 56
		wire, err := json.Marshal(previous)
		require.NoError(t, err)
		require.True(t, ContractStale(string(wire)))
		require.True(t, RuntimeContractStale(string(wire), false))
	})
}
