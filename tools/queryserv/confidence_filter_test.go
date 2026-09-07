package queryserv

import (
	"testing"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

func TestToGraphQueryConfidencePreservesUnknownSelectorsForDiagnostics(t *testing.T) {
	filter := toGraphQueryConfidence(toolscontract.ConfidenceFilter{
		Origins: []string{"unsupported"},
		States:  []string{"invalid"},
	})
	if len(filter.Origins) != 1 || filter.Origins[0] != "unsupported" {
		t.Fatalf("origins = %#v", filter.Origins)
	}
	if len(filter.States) != 1 || filter.States[0] != querypolicy.ResolutionState("invalid") {
		t.Fatalf("states = %#v", filter.States)
	}
}
