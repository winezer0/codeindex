package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCallablePositionRevisionsRejectIncompleteRanges forces rebuilding graphs with incomplete callable facts.
func TestCallablePositionRevisionsRejectIncompleteRanges(t *testing.T) {
	for _, test := range []struct {
		language string
		current  int
	}{
		{"csharp", 66},
		{"php", 72},
		{"python", 73},
	} {
		t.Run(test.language, func(t *testing.T) {
			require.Equal(t, test.current, currentMetadata().ExtractorRevisions[test.language])
			previous := currentMetadata()
			previous.ExtractorRevisions[test.language] = test.current - 1
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
