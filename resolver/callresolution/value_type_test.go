package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveValueType verifies scope-tier precedence and ambiguity handling.
func TestResolveValueType(t *testing.T) {
	t.Parallel()
	a := &basetypes.Node{ID: "a", Kind: basetypes.KindType}
	b := &basetypes.Node{ID: "b", Kind: basetypes.KindType}
	tests := []struct {
		name  string
		facts []ValueTypeFact
		want  string
	}{
		{name: "same file", facts: []ValueTypeFact{{Node: b, Reachable: true}, {Node: a, SameFile: true}}, want: "a"},
		{name: "reachable", facts: []ValueTypeFact{{Node: b, Reachable: true}, {Node: a}}, want: "b"},
		{name: "repository", facts: []ValueTypeFact{{Node: a, SameRepository: true}, {Node: b}}, want: "a"},
		{name: "single", facts: []ValueTypeFact{{Node: b}}, want: "b"},
		{name: "ambiguous", facts: []ValueTypeFact{{Node: a}, {Node: b}}},
		{name: "invalid", facts: []ValueTypeFact{{Node: &basetypes.Node{ID: "m", Kind: basetypes.KindMethod}}, {Node: nil}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveValueType(test.facts)
			if got == nil && test.want == "" {
				return
			}
			if got == nil || got.ID != test.want {
				t.Fatalf("ResolveValueType() = %#v, want %q", got, test.want)
			}
		})
	}
}
