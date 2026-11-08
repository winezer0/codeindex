package analysiscontract

import (
	"encoding/json"
	"testing"
)

// TestGoCallableConstantFactsInvalidatePriorGraphs rejects snapshots with callable constant records.
func TestGoCallableConstantFactsInvalidatePriorGraphs(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["go"] = 92
	wire, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if !ContractStale(string(wire)) || !RuntimeContractStale(string(wire), false) {
		t.Fatal("callable constant facts remained accepted under the current contract")
	}
}
