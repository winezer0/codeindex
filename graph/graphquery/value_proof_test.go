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
		{"candidate value", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeValueFlow, Meta: map[string]any{basetypes.MetaCandidate: true}}}}, basetypes.ValueProofCandidate},
		{"potential relation", Path{State: querypolicy.StatePotential, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeValueFlow}}}, basetypes.ValueProofCandidate},
		{"missing edge", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{nil, {Kind: basetypes.EdgeValueFlow}}}, basetypes.ValueProofCandidate},
		{"execution only", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeCalls}}}, ""},
		{"access only", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeReads}}}, ""},
		{"opaque execution return", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeCalls, To: "f"}, {Kind: basetypes.EdgeReturnsTo, From: "f"}, {Kind: basetypes.EdgeArgOf}}}, basetypes.ValueProofCandidate},
		{"owned request source", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeCalls, To: "request"}, {Kind: basetypes.EdgeReturnsTo, From: "request", Meta: map[string]any{basetypes.MetaSemanticCategory: "query_get", basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "request-site", basetypes.MetaReturnPosition: 0}}, {Kind: basetypes.EdgeArgOf}}}, basetypes.ValueProofVerified},
		{"execution context before explicit value", Path{State: querypolicy.StateResolved, Edges: []*basetypes.Edge{{Kind: basetypes.EdgeRouteToHandler}, {Kind: basetypes.EdgeCalls}, {Kind: basetypes.EdgeValueFlow}}}, basetypes.ValueProofVerified},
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
