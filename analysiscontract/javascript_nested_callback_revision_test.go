package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestJavaScriptNestedCallbackRevisionRejectsPreviousGraph protects stored flow facts.
func TestJavaScriptNestedCallbackRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["javascript"] = 42
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}

// TestNestedCallResultRevisionsRejectPreviousGraphs prevents reuse of misbound chained-call results.
func TestNestedCallResultRevisionsRejectPreviousGraphs(t *testing.T) {
	for _, change := range []struct {
		name  string
		apply func(*ContractMetadata)
	}{
		{"parser", func(m *ContractMetadata) { m.ParserContractRevision = 118 }},
		{"javascript", func(m *ContractMetadata) { m.ExtractorRevisions["javascript"] = 43 }},
		{"typescript", func(m *ContractMetadata) { m.ExtractorRevisions["typescript"] = 126 }},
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
