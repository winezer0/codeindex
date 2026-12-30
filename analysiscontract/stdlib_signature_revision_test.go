package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSignatureRevisionsRejectPreviousGraphs rejects caches without alternative signatures or actual receiver writes.
func TestSignatureRevisionsRejectPreviousGraphs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ContractMetadata)
	}{
		{"parser", func(m *ContractMetadata) { m.ParserContractRevision = 146 }},
		{"resolver", func(m *ContractMetadata) { m.ResolverRuleRevision = 151 }},
		{"catalog", func(m *ContractMetadata) { m.StdlibCatalogRevision = 36 }},
		{"builtin", func(m *ContractMetadata) { m.BuiltinCatalogRevision = 6 }},
		{"java", func(m *ContractMetadata) { m.ExtractorRevisions["java"] = 69 }},
		{"python", func(m *ContractMetadata) { m.ExtractorRevisions["python"] = 78 }},
		{"go", func(m *ContractMetadata) { m.ExtractorRevisions["go"] = 114 }},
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
