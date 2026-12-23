package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCallIdentityRevisionRejectsPreviousGraphs invalidates pre-fix parser and resolver facts independently.
func TestCallIdentityRevisionRejectsPreviousGraphs(t *testing.T) {
	for _, test := range []struct {
		name     string
		previous func(*ContractMetadata)
	}{
		{"anonymous owner", func(m *ContractMetadata) { m.ParserContractRevision = 133 }},
		{"static element type", func(m *ContractMetadata) { m.ExtractorRevisions["go"] = 108 }},
		{"candidate identity", func(m *ContractMetadata) { m.ResolverRuleRevision = 130 }},
		{"promoted call mutation", func(m *ContractMetadata) { m.ResolverRuleRevision = 135 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			old := currentMetadata()
			test.previous(&old)
			wire, err := json.Marshal(old)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
