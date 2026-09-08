package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveTypeRelation verifies kind filtering, reachability, ordering, and ambiguity.
func TestResolveTypeRelation(t *testing.T) {
	t.Parallel()
	typeA := &basetypes.Node{ID: "a", Kind: basetypes.KindType}
	typeB := &basetypes.Node{ID: "b", Kind: basetypes.KindType}
	iface := &basetypes.Node{ID: "i", Kind: basetypes.KindInterface}
	method := &basetypes.Node{ID: "m", Kind: basetypes.KindMethod}
	tests := []struct {
		name string
		req  TypeRelationRequest
		want string
	}{
		{name: "single type", req: TypeRelationRequest{EdgeKind: basetypes.EdgeExtends, Facts: []TypeRelationFact{{Node: typeA}}}, want: "a"},
		{name: "reachable sorted", req: TypeRelationRequest{EdgeKind: basetypes.EdgeExtends, Facts: []TypeRelationFact{{Node: typeB, Reachable: true}, {Node: typeA, Reachable: true}}}, want: "a"},
		{name: "ambiguous", req: TypeRelationRequest{EdgeKind: basetypes.EdgeExtends, Facts: []TypeRelationFact{{Node: typeA}, {Node: typeB}}}},
		{name: "implements interface", req: TypeRelationRequest{EdgeKind: basetypes.EdgeImplements, Facts: []TypeRelationFact{{Node: iface}}}, want: "i"},
		{name: "extends excludes interface", req: TypeRelationRequest{EdgeKind: basetypes.EdgeExtends, Facts: []TypeRelationFact{{Node: iface}}}},
		{name: "invalid kinds ignored", req: TypeRelationRequest{EdgeKind: basetypes.EdgeExtends, Facts: []TypeRelationFact{{Node: method}, {Node: nil}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveTypeRelation(test.req)
			if got == nil && test.want == "" {
				return
			}
			if got == nil || got.ID != test.want {
				t.Fatalf("ResolveTypeRelation() = %#v, want %q", got, test.want)
			}
		})
	}
}

// TestResolveRelationTarget verifies direct-target precedence and scoped uniqueness.
func TestResolveRelationTarget(t *testing.T) {
	t.Parallel()
	a := &basetypes.Node{ID: "a", Kind: basetypes.KindType}
	b := &basetypes.Node{ID: "b", Kind: basetypes.KindType}
	if got := ResolveRelationTarget(basetypes.EdgeExtends, RelationTargetFact{Node: a, Allowed: true}, []RelationTargetFact{{Node: b, Allowed: true}}); got != a {
		t.Fatalf("direct target = %#v", got)
	}
	if got := ResolveRelationTarget(basetypes.EdgeExtends, RelationTargetFact{}, []RelationTargetFact{{Node: a, Allowed: true}, {Node: a, Allowed: true}}); got != a {
		t.Fatalf("deduplicated target = %#v", got)
	}
	if got := ResolveRelationTarget(basetypes.EdgeExtends, RelationTargetFact{}, []RelationTargetFact{{Node: a, Allowed: true}, {Node: b, Allowed: true}}); got != nil {
		t.Fatalf("ambiguous target = %#v", got)
	}
}
