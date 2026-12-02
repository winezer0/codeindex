package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDynamicTargetRevisionsRejectPreviousGraphs prevents reuse of name-only callable targets.
func TestDynamicTargetRevisionsRejectPreviousGraphs(t *testing.T) {
	for _, field := range []string{"parser", "resolver", "php", "rust", "go", "java", "csharp", "kotlin", "python", "javascript", "typescript", "c", "cpp", "mybatis"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			switch field {
			case "parser":
				previous.ParserContractRevision = 125
			case "resolver":
				previous.ResolverRuleRevision = 122
			case "php":
				previous.ExtractorRevisions[field] = 69
			case "rust":
				previous.ExtractorRevisions[field] = 70
			case "go":
				previous.ExtractorRevisions[field] = 101
			case "java":
				previous.ExtractorRevisions[field] = 61
			case "csharp":
				previous.ExtractorRevisions[field] = 64
			case "kotlin":
				previous.ExtractorRevisions[field] = 41
			case "python":
				previous.ExtractorRevisions[field] = 71
			case "javascript":
				previous.ExtractorRevisions[field] = 44
			case "typescript":
				previous.ExtractorRevisions[field] = 127
			case "c":
				previous.ExtractorRevisions[field] = 29
			case "cpp":
				previous.ExtractorRevisions[field] = 53
			case "mybatis":
				delete(previous.ExtractorRevisions, field)
			}
			wire, err := json.Marshal(previous)
			require.NoError(t, err)
			require.True(t, ContractStale(string(wire)))
			require.True(t, RuntimeContractStale(string(wire), false))
		})
	}
}
