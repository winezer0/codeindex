package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestStoredReceiverRevisionsRejectPreviousGraphs rejects missing access-local references and stale catalog models.
func TestStoredReceiverRevisionsRejectPreviousGraphs(t *testing.T) {
	for _, field := range []string{"parser", "java", "resolver", "stdlib"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 149
			case "java":
				previous.ExtractorRevisions["java"] = 72
			case "resolver":
				previous.ResolverRuleRevision = 150
			case "stdlib":
				previous.StdlibCatalogRevision = 34
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
