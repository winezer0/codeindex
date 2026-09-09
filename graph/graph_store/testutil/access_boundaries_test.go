package testutil

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestMaterializeParserAccessBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		node  *basetypes.Node
		state basetypes.AccessBoundaryState
	}{
		{name: "empty facts become complete", node: &basetypes.Node{AccessBoundaryState: basetypes.AccessBoundaryStateParsed}, state: basetypes.AccessBoundaryStateComplete},
		{name: "missing identity remains incomplete", node: &basetypes.Node{AccessBoundaryState: basetypes.AccessBoundaryStateParsed, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopePackage, Origin: basetypes.AccessBoundaryOriginDeclaration}}}, state: basetypes.AccessBoundaryStateIncomplete},
		{name: "scoped parser facts remain parsed", node: &basetypes.Node{ScopeID: "scope", AccessBoundaryState: basetypes.AccessBoundaryStateParsed}, state: basetypes.AccessBoundaryStateParsed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			MaterializeParserAccessBoundaries(test.node)
			if test.node.AccessBoundaryState != test.state {
				t.Fatalf("state = %q, want %q", test.node.AccessBoundaryState, test.state)
			}
		})
	}
}

func TestMaterializeParserNodes(t *testing.T) {
	nodes := []*basetypes.Node{{AccessBoundaryState: basetypes.AccessBoundaryStateParsed}, nil}
	MaterializeParserNodes(nodes)
	if nodes[0].AccessBoundaryState != basetypes.AccessBoundaryStateComplete {
		t.Fatalf("state = %q", nodes[0].AccessBoundaryState)
	}
}
