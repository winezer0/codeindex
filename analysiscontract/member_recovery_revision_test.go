package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMemberRecoveryRejectsPriorGraphs invalidates missing macro, owner and extension facts.
func TestMemberRecoveryRejectsPriorGraphs(t *testing.T) {
	for _, field := range []string{"parser", "cpp", "csharp", "resolver"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 48
			case "resolver":
				previous.ResolverRuleRevision = 47
			case "cpp":
				previous.ExtractorRevisions[field] = 23
			case "csharp":
				previous.ExtractorRevisions[field] = 37
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}

// TestCppRedeclarationsRejectPriorGraphs requires rebuilding graphs without strict redeclaration evidence.
func TestCppRedeclarationsRejectPriorGraphs(t *testing.T) {
	for _, field := range []string{"parser", "cpp", "resolver"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 50
			case "cpp":
				previous.ExtractorRevisions[field] = 25
			case "resolver":
				previous.ResolverRuleRevision = 49
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
