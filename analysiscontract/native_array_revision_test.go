package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNativeArrayCallMutationRevisionRejectsPreviousGraph rejects indexes lacking array argument effects.
func TestNativeArrayCallMutationRevisionRejectsPreviousGraph(t *testing.T) {
	for language, revision := range map[string]int{"c": 27, "cpp": 50} {
		t.Run(language, func(t *testing.T) {
			previous := currentMetadata()
			previous.ExtractorRevisions[language] = revision
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
		})
	}
}
