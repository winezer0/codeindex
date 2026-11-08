package flowquery

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestReachedOperationLossKeepsNegativePairsIncomplete preserves operation uncertainty only for its reached root.
func TestReachedOperationLossKeepsNegativePairsIncomplete(t *testing.T) {
	diagnostic := &basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, NodeID: "operation", FilePath: "unit.go", Line: 3, Column: 7}
	for _, found := range []bool{false, true} {
		t.Run(map[bool]string{false: "negative pairs", true: "one proved path"}[found], func(t *testing.T) {
			result := toolscontract.FlowPathResult{FlowEvidence: toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{{
				ID: "loss", Code: diagnostic.Code, Scope: analysiscontract.GapScopeRoot, From: "source-a",
				PrefixNodeIDs: []string{"source-a", "branch", "operation"}, BreakpointNodeID: "operation", Diagnostic: diagnostic,
			}}}}
			if found {
				result.Paths = []toolscontract.GraphPath{{ID: "proved", NodeIDs: []string{"source-a", "target-a"}}}
			}
			existing := map[string]bool{"source-a": true, "source-b": true, "target-a": true, "target-b": true}
			pairs := pairResults([]string{"source-a", "source-b"}, []string{"target-a", "target-b"}, existing, result)
			want := []toolscontract.FlowPairResult{
				{SourceID: "source-a", TargetID: "target-a", State: toolscontract.FlowPairIncomplete, GapIDs: []string{"loss"}},
				{SourceID: "source-a", TargetID: "target-b", State: toolscontract.FlowPairIncomplete, GapIDs: []string{"loss"}},
				{SourceID: "source-b", TargetID: "target-a", State: toolscontract.FlowPairNoPath},
				{SourceID: "source-b", TargetID: "target-b", State: toolscontract.FlowPairNoPath},
			}
			if found {
				want[0] = toolscontract.FlowPairResult{SourceID: "source-a", TargetID: "target-a", State: toolscontract.FlowPairFound, PathIDs: []string{"proved"}}
			}
			if !reflect.DeepEqual(pairs, want) {
				t.Fatalf("pairs=%+v, want %+v", pairs, want)
			}
			if result.Gaps[0].To != "" || result.Gaps[0].TargetNodeID != "" || result.Gaps[0].Diagnostic != diagnostic {
				t.Fatalf("source operation provenance changed: %+v", result.Gaps[0])
			}
		})
	}
}
