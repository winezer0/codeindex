package dataflow

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestReceiverCallPositions verifies exact column matching and unknown convention rejection.
func TestReceiverCallPositions(t *testing.T) {
	for _, test := range []struct {
		name, mode, want string
		position, column int
	}{
		{"bound", basetypes.CallReceiverBound, "formal", 1, 4},
		{"explicit receiver", basetypes.CallReceiverExplicit, "receiver", 1, 4},
		{"explicit ordinary", basetypes.CallReceiverExplicit, "formal", 2, 4},
		{"unknown", "", "", 1, 4},
		{"wrong occurrence", basetypes.CallReceiverExplicit, "", 2, 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			nodes := []*basetypes.Node{{ID: "caller", Kind: basetypes.KindFunction}, {ID: "callee", Kind: basetypes.KindMethod}, {ID: "receiver", Kind: basetypes.KindParam, Meta: map[string]any{basetypes.MetaParameterKind: basetypes.ParameterReceiver, basetypes.MetaPosition: 0}}, {ID: "formal", Kind: basetypes.KindParam, Meta: map[string]any{basetypes.MetaPosition: 1}}}
			edges := []*basetypes.Edge{{From: "receiver", To: "callee", Kind: basetypes.EdgeParamOf}, {From: "formal", To: "callee", Kind: basetypes.EdgeParamOf}, {From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "call.go", Line: 3, SourceCol: test.column, Meta: map[string]any{basetypes.MetaCallReceiverMode: test.mode}}}
			if err := graph.AddBatchContext(t.Context(), nodes, edges); err != nil {
				t.Fatal(err)
			}
			argument := &basetypes.Edge{To: "callee", SourceFile: "call.go", Line: 3, SourceCol: 4, Meta: map[string]any{basetypes.MetaCallerCallable: "caller"}}
			got, err := positionalArgumentTarget(t.Context(), graph, argument, test.position)
			if err != nil || got != test.want {
				t.Fatalf("got %q error=%v want %q", got, err, test.want)
			}
		})
	}
}
