package testutil

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestMaterializeParserAccessScopes(t *testing.T) {
	tests := []struct {
		name  string
		node  *basetypes.Node
		state basetypes.AccessScopeState
	}{
		{name: "empty facts become complete", node: &basetypes.Node{AccessScopeState: basetypes.AccessScopeStateParsed}, state: basetypes.AccessScopeStateComplete},
		{name: "missing identity remains incomplete", node: &basetypes.Node{AccessScopeState: basetypes.AccessScopeStateParsed, AccessScopes: []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopePackage, Origin: basetypes.AccessScopeOriginDeclaration}}}, state: basetypes.AccessScopeStateIncomplete},
		{name: "scoped parser facts remain parsed", node: &basetypes.Node{ScopeID: "scope", AccessScopeState: basetypes.AccessScopeStateParsed}, state: basetypes.AccessScopeStateParsed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			MaterializeParserAccessScopes(test.node)
			if test.node.AccessScopeState != test.state {
				t.Fatalf("state = %q, want %q", test.node.AccessScopeState, test.state)
			}
		})
	}
}

func TestMaterializeParserNodes(t *testing.T) {
	nodes := []*basetypes.Node{{AccessScopeState: basetypes.AccessScopeStateParsed}, nil}
	MaterializeParserNodes(nodes)
	if nodes[0].AccessScopeState != basetypes.AccessScopeStateComplete {
		t.Fatalf("state = %q", nodes[0].AccessScopeState)
	}
}
