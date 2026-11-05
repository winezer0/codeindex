package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNestedCallbackRevisionsRejectPreviousGraphs verifies both analysis boundaries.
func TestNestedCallbackRevisionsRejectPreviousGraphs(t *testing.T) {
	for _, change := range []struct {
		name  string
		apply func(*ContractMetadata)
	}{
		{"parser", func(m *ContractMetadata) { m.ParserContractRevision = 114 }},
		{"extractor", func(m *ContractMetadata) { m.ExtractorRevisions["typescript"] = 125 }},
		{"resolver", func(m *ContractMetadata) { m.ResolverRuleRevision = 107 }},
	} {
		t.Run(change.name, func(t *testing.T) {
			previous := currentMetadata()
			change.apply(&previous)
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
		})
	}
}
