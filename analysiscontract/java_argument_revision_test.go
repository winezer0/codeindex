package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestJavaArgumentRevisionsRejectMissingFacts invalidates graphs predating lexical argument hints and bounded conversion rules.
func TestJavaArgumentRevisionsRejectMissingFacts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ContractMetadata)
	}{
		{"parser", func(m *ContractMetadata) { m.ParserContractRevision = 142 }},
		{"extractor", func(m *ContractMetadata) { m.ExtractorRevisions["java"] = 65 }},
		{"resolver", func(m *ContractMetadata) { m.ResolverRuleRevision = 143 }},
		{"catalog", func(m *ContractMetadata) { m.StdlibCatalogRevision = 27 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := currentMetadata()
			tc.change(&previous)
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
