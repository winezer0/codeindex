package analysiscontract

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

// TestJavaBindingRevisionRejectsPreviousGraphs invalidates pre-field-projection and stale-factory decisions.
func TestJavaBindingRevisionRejectsPreviousGraphs(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*ContractMetadata)
	}{
		{"parser", func(m *ContractMetadata) { m.ParserContractRevision = 150 }},
		{"extractor", func(m *ContractMetadata) { m.ExtractorRevisions["java"] = 73 }},
		{"resolver", func(m *ContractMetadata) { m.ResolverRuleRevision = 153 }},
		{"receiver identity parser", func(m *ContractMetadata) { m.ParserContractRevision = 151 }},
		{"receiver identity extractor", func(m *ContractMetadata) { m.ExtractorRevisions["java"] = 74 }},
		{"callshape and contextual receiver", func(m *ContractMetadata) { m.ResolverRuleRevision = 154 }},
		{"receiver content parser", func(m *ContractMetadata) { m.ParserContractRevision = 152 }},
		{"receiver content extractor", func(m *ContractMetadata) { m.ExtractorRevisions["java"] = 75 }},
		{"receiver content consumer", func(m *ContractMetadata) { m.ResolverRuleRevision = 155 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			previous := currentMetadata()
			test.change(&previous)
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
