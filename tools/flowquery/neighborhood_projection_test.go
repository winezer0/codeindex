package flowquery

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestNeighborhoodRootKeepsGapOwnership verifies local and global uncertainty independently.
func TestNeighborhoodRootKeepsGapOwnership(t *testing.T) {
	base := toolscontract.FlowNeighborhoodResult{Direction: toolscontract.FlowDirectionForward,
		FlowEvidence: toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{
			{ID: "local", Scope: analysiscontract.GapScopeRoot, From: "a", Code: "value_definition_missing"},
			{ID: "global", Scope: analysiscontract.GapScopeQuery, Code: "unknown_global_loss"},
		}}}
	for _, root := range []string{"a", "b"} {
		t.Run(root, func(t *testing.T) {
			got := neighborhoodRoot(root, true, base)
			want := toolscontract.FlowRootResult{RootID: root, State: toolscontract.FlowRootIncomplete}
			if root == "a" {
				want.GapIDs = []string{"local"}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("root=%+v, want %+v", got, want)
			}
		})
	}
	base.Gaps = base.Gaps[:1]
	if got := neighborhoodRoot("b", true, base); got.State != toolscontract.FlowRootNoPath || len(got.GapIDs) != 0 {
		t.Fatalf("unrelated root inherited local gap: %+v", got)
	}
	base.Truncated, base.TruncationReason = true, graphquery.TruncationPathBudget
	if got := neighborhoodRoot("b", true, base); got.State != toolscontract.FlowRootNotEvaluated {
		t.Fatalf("unprocessed root = %+v", got)
	}
	if got := neighborhoodRoot("missing", false, base); got.State != toolscontract.FlowRootMissing {
		t.Fatalf("missing root = %+v", got)
	}
}
