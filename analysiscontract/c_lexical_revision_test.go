package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCLexicalRevisionsInvalidatePreviousGraph prevents reuse of pre-lexical C identities.
func TestCLexicalRevisionsInvalidatePreviousGraph(t *testing.T) {
	for _, field := range []string{"parser", "resolver", "extractor"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 41
			case "resolver":
				previous.ResolverRuleRevision = 44
			case "extractor":
				previous.ExtractorRevisions["c"] = 4
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
