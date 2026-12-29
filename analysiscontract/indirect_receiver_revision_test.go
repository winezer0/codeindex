package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestIndirectReceiverRevisionsRejectPreviousGraphs rejects missing local-return dependencies and stale receiver identities.
func TestIndirectReceiverRevisionsRejectPreviousGraphs(t *testing.T) {
	for _, field := range []string{"parser", "java", "resolver", "stdlib"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 147
			case "java":
				previous.ExtractorRevisions["java"] = 70
			case "resolver":
				previous.ResolverRuleRevision = 149
			case "stdlib":
				previous.StdlibCatalogRevision = 32
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
