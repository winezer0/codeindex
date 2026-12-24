package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSourceColumnContractsRejectStaleFacts prevents mixing old occurrence identities with new projections.
func TestSourceColumnContractsRejectStaleFacts(t *testing.T) {
	for _, component := range []string{"parser", "resolver", "c", "cpp", "csharp", "go", "java", "javascript", "kotlin", "php", "python", "rust", "typescript"} {
		t.Run(component, func(t *testing.T) {
			previous := currentMetadata()
			switch component {
			case "parser":
				previous.ParserContractRevision = 137
			case "resolver":
				previous.ResolverRuleRevision = 136
			default:
				previous.ExtractorRevisions[component]--
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
