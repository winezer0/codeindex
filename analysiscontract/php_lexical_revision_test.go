package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPHPLexicalRevisionsRejectPreviousGraph invalidates persisted facts and import decisions.
func TestPHPLexicalRevisionsRejectPreviousGraph(t *testing.T) {
	for _, field := range []string{"parser", "resolver", "extractor", "imports"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 40
			case "resolver":
				previous.ResolverRuleRevision = 43
			case "extractor":
				previous.ExtractorRevisions["php"] = 35
			case "imports":
				previous.ImportSemanticsRevision = 8
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
