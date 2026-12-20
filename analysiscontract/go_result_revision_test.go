package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestQualifiedSemanticReceiverRejectsPriorGraphs invalidates graphs that split promoted calls from their argument bindings.
func TestQualifiedSemanticReceiverRejectsPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 129
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
	require.True(t, RuntimeContractStale(string(wire), true))
}

// TestReceiverAllocationBindingsRejectPriorGraphs invalidates graphs missing default-receiver allocation proof.
func TestReceiverAllocationBindingsRejectPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 124
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

// TestReceiverFieldEvidenceRejectsPriorGraphs invalidates graphs with unscoped or candidate field decisions.
func TestReceiverFieldEvidenceRejectsPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 123
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

// TestBaseReceiverIdentityRejectsPriorGraphs invalidates graphs without lexical receiver objects.
func TestBaseReceiverIdentityRejectsPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 95
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
}

// TestReturnBindingOriginsRejectPriorGraphs prevents stale return-assignment weights.
func TestReturnBindingOriginsRejectPriorGraphs(t *testing.T) {
	for language, revision := range map[string]int{"go": 94, "java": 60} {
		t.Run(language, func(t *testing.T) {
			previous := currentMetadata()
			previous.ExtractorRevisions[language] = revision
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}

// TestModelResultOriginsRejectPriorGraphs invalidates prior fixed model propagation weights.
func TestModelResultOriginsRejectPriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 118
	wire, err := json.Marshal(previous)
	require.NoError(t, err)
	require.True(t, ContractStale(string(wire)))
	require.True(t, RuntimeContractStale(string(wire), false))
}

// TestParenthesizedResultsRejectPriorGraphs invalidates each grammar's prior result-binding contract.
func TestParenthesizedResultsRejectPriorGraphs(t *testing.T) {
	for language, revision := range map[string]int{
		"go": 62, "python": 52, "javascript": 16, "typescript": 103,
		"java": 35, "csharp": 39, "php": 38, "kotlin": 20,
		"rust": 45, "c": 7, "cpp": 27,
	} {
		t.Run(language, func(t *testing.T) {
			previous := currentMetadata()
			previous.ExtractorRevisions[language] = revision
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
