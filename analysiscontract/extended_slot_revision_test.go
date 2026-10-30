package analysiscontract

import (
	"encoding/json"
	"testing"
)

// TestExtendedSlotRevisionRejectsPriorGraph invalidates facts without fixed spread, tail and reference identities.
func TestExtendedSlotRevisionRejectsPriorGraph(t *testing.T) {
	for _, field := range []string{"parser", "python", "javascript", "typescript", "php", "csharp", "kotlin", "rust", "cpp"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 58
			} else {
				previous.ExtractorRevisions[field]--
			}
			wire, err := json.Marshal(previous)
			if err != nil {
				t.Fatal(err)
			}
			if !ContractStale(string(wire)) || !RuntimeContractStale(string(wire), false) {
				t.Fatal("previous binding analysis identity was accepted")
			}
		})
	}
}
