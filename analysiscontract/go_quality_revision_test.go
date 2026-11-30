package analysiscontract

import (
	"encoding/json"
	"testing"
)

// TestGoQualityRepairRejectsPriorGraphs rejects stale closures, zero definitions and damaged documentation.
func TestGoQualityRepairRejectsPriorGraphs(t *testing.T) {
	for _, field := range []string{"extractor", "catalog", "parser"} {
		t.Run(field, func(t *testing.T) {
			previous := currentMetadata()
			if field == "extractor" {
				previous.ExtractorRevisions["go"] = 98
			} else if field == "catalog" {
				previous.StdlibCatalogRevision = 18
			} else {
				previous.ParserContractRevision = 120
			}
			wire, err := json.Marshal(previous)
			if err != nil {
				t.Fatal(err)
			}
			if !ContractStale(string(wire)) || !RuntimeContractStale(string(wire), false) {
				t.Fatalf("prior %s quality facts remained accepted", field)
			}
		})
	}
}
