package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCSharpInheritanceRevisionRejectsIncompleteGraphs rejects indexes that could omit derived interfaces.
func TestCSharpInheritanceRevisionRejectsIncompleteGraphs(t *testing.T) {
	for _, field := range []string{"parser", "csharp"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 45
			} else {
				previous.ExtractorRevisions[field] = 36
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
