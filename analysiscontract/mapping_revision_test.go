package analysiscontract

import (
	"encoding/json"
	"testing"
)

// TestPythonMappingRevisionRejectsPriorGraph requires rebuilding facts without fixed dictionary expansion.
func TestPythonMappingRevisionRejectsPriorGraph(t *testing.T) {
	for _, field := range []string{"parser", "python"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "parser" {
				previous.ParserContractRevision = 57
			} else {
				previous.ExtractorRevisions["python"] = 54
			}
			wire, err := json.Marshal(previous)
			if err != nil {
				t.Fatal(err)
			}
			if !ContractStale(string(wire)) || !RuntimeContractStale(string(wire), false) {
				t.Fatal("previous mapping analysis identity was accepted")
			}
		})
	}
}
