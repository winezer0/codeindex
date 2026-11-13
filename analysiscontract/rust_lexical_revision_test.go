package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRustAssignmentRevisionRejectsMergedDefinitions requires rebuilding graphs with reused write identities.
func TestRustAssignmentRevisionRejectsMergedDefinitions(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["rust"] = 68
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

func TestRustLexicalRevisionsRejectPreviousGraph(t *testing.T) {
	for _, field := range []string{"parser", "resolver", "extractor"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 39
			case "resolver":
				previous.ResolverRuleRevision = 42
			case "extractor":
				previous.ExtractorRevisions["rust"] = 41
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
