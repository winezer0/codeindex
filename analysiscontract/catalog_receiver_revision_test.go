package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCatalogReceiverRevisionsInvalidatePreviousGraph rejects graphs missing lexical catalog receiver proof.
func TestCatalogReceiverRevisionsInvalidatePreviousGraph(t *testing.T) {
	for _, field := range []string{"parser", "resolver", "csharp", "rust"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 43
			case "resolver":
				previous.ResolverRuleRevision = 46
			case "csharp":
				previous.ExtractorRevisions[field] = 35
			case "rust":
				previous.ExtractorRevisions[field] = 42
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
