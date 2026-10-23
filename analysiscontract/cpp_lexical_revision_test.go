package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCppLexicalRevisionsInvalidatePreviousGraph rejects graphs without authoritative C++ facts.
func TestCppLexicalRevisionsInvalidatePreviousGraph(t *testing.T) {
	for _, field := range []string{"parser", "resolver", "extractor"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 42
			case "resolver":
				previous.ResolverRuleRevision = 45
			case "extractor":
				previous.ExtractorRevisions["cpp"] = 21
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
