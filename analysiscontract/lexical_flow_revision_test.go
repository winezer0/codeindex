package analysiscontract

import (
	"encoding/json"
	"testing"
)

// TestLexicalFlowRejectsNameOnlySnapshots invalidates prior Go storage and shared capture endpoint decisions.
func TestLexicalFlowRejectsNameOnlySnapshots(t *testing.T) {
	for _, field := range []string{"go", "parser"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "go" {
				previous.ExtractorRevisions["go"] = 99
			} else {
				previous.ParserContractRevision = 121
			}
			wire, err := json.Marshal(previous)
			if err != nil {
				t.Fatal(err)
			}
			if !ContractStale(string(wire)) || !RuntimeContractStale(string(wire), false) {
				t.Fatalf("name-only %s snapshots remained current", field)
			}
		})
	}
}
