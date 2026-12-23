package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestEmitterFileIdentityRevision rejects graphs with path-normalized namespace identities.
func TestEmitterFileIdentityRevision(t *testing.T) {
	previous := currentMetadata()
	previous.ParserContractRevision = 126
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

// TestPHPDeterministicLexicalRevision rejects snapshots with unstable branch binding order.
func TestPHPDeterministicLexicalRevision(t *testing.T) {
	require.Equal(t, 72, currentMetadata().ExtractorRevisions["php"])
	previous := currentMetadata()
	previous.ExtractorRevisions["php"] = 70
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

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

// TestPHPOpaqueMutationRevisionRejectsPreviousGraph prevents reusing graphs without mutable call effects.
func TestPHPOpaqueMutationRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["php"] = 64
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}

// TestPHPCurlContentModeRevisionRejectsPreviousGraph prevents reuse without literal option-array facts.
func TestPHPCurlContentModeRevisionRejectsPreviousGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["php"] = 68
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}
