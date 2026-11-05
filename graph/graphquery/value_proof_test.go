package graphquery

import (
	"testing"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestValueProofOf keeps relation resolution separate from uncertainty in value evidence.
func TestValueProofOf(t *testing.T) {
	for _, test := range []struct {
		name string
		path Path
		want string
	}{
		{"empty", Path{}, ""},
		{"resolved", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeValueFlow}}}, basetypes.ValueProofVerified},
		{"candidate value", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Meta: map[string]any{basetypes.MetaCandidate: true}}}}, basetypes.ValueProofCandidate},
		{"potential relation", Path{State: querypolicy.StatePotential, Edges: []*basetypes.Edge{{}}}, basetypes.ValueProofCandidate},
		{"missing edge", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{nil}}, basetypes.ValueProofCandidate},
		{"structural call through", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeArgOf, To: "f"}, {Kind: basetypes.EdgeReturnsTo, From: "f"}}}, basetypes.ValueProofCandidate},
		{"reverse structural call through", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeReturnsTo, From: "f"}, {Kind: basetypes.EdgeArgOf, To: "f"}}}, basetypes.ValueProofCandidate},
		{"different callables", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeArgOf, To: "f"}, {Kind: basetypes.EdgeReturnsTo, From: "g"}}}, basetypes.ValueProofVerified},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := ValueProofOf(test.path); got != test.want {
				t.Fatalf("proof=%q want=%q", got, test.want)
			}
		})
	}
}
