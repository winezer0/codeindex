package pipeline

import (
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
)

// TestRecordValueBindingBudgetPersistsLocalIncompleteMarker verifies the persisted query completeness contract.
func TestRecordValueBindingBudgetPersistsLocalIncompleteMarker(t *testing.T) {
	graph := graph_memory.New()
	owner := &basetypes.Node{ID: "owner", Name: "handle", Kind: basetypes.KindFunction, FilePath: "main.go", Meta: map[string]any{}}
	if err := graph.AddNodeContext(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	budget := &resolver.ValueBindingBudgetError{
		Operation:  "materialize_params",
		Diagnostic: basetypes.StageDiagnostic{FilePath: "main.go", Symbol: owner.ID, NodeID: owner.ID, Line: 9, Column: 4, Count: 1},
		LimitName:  "value_binding_budget", Observed: 9, Limit: 8,
	}
	if err := recordValueBindingBudget(t.Context(), graph, nil, budget); err != nil {
		t.Fatal(err)
	}
	stored, err := graph.GetNodeContext(t.Context(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || !slices.Contains(basetypes.ValueFlowGapCodes(stored), basetypes.GapValueBindingBudget) {
		t.Fatalf("local incomplete marker was not persisted: %#v", stored)
	}
	diagnostics, err := basetypes.ValueFlowDiagnostics(stored)
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 1 || diagnostics[0].Symbol != owner.ID || diagnostics[0].FilePath != "main.go" ||
		diagnostics[0].Line != 9 || diagnostics[0].Column != 4 || diagnostics[0].Message == "" {
		t.Fatalf("budget diagnostic = %#v", diagnostics)
	}
}
