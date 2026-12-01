package analysiscontract

import (
	"encoding/json"
	"testing"
)

// TestParseBudgetRejectsFixedDeadlineSnapshots invalidates graphs built with the old source budget.
func TestParseBudgetRejectsFixedDeadlineSnapshots(t *testing.T) {
	previous := currentMetadata()
	previous.ParserContractRevision = 122
	wire, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if !ContractStale(string(wire)) || !RuntimeContractStale(string(wire), false) {
		t.Fatal("fixed-deadline parser snapshots remained current")
	}
}
