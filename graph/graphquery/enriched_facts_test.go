package graphquery

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestCloneEnrichedAccessScopes preserves both representation and independent nested grants.
func TestCloneEnrichedAccessScopes(t *testing.T) {
	for _, test := range []struct {
		name   string
		scopes []basetypes.AccessScopeFact
	}{
		{name: "nil"},
		{name: "empty", scopes: []basetypes.AccessScopeFact{}},
		{name: "nil grants", scopes: []basetypes.AccessScopeFact{{}}},
		{name: "empty grants", scopes: []basetypes.AccessScopeFact{{Grants: []basetypes.AccessGrant{}}}},
		{name: "nested grants", scopes: []basetypes.AccessScopeFact{{Grants: []basetypes.AccessGrant{{Identity: "original"}}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{ID: "node", AccessScopes: test.scopes, AccessScopeState: basetypes.AccessScopeStateComplete}
			cloned := CloneEnrichedFactSet(&EnrichedFactSet{Nodes: []*basetypes.Node{node}})
			if !reflect.DeepEqual(node, cloned.Nodes[0]) {
				t.Fatalf("clone changed access facts: want=%#v got=%#v", node.AccessScopes, cloned.Nodes[0].AccessScopes)
			}
			merged, err := MergeNodeCompleteness(node, nil)
			if err != nil || !reflect.DeepEqual(node, merged) {
				t.Fatalf("merge changed access facts: got=%+v err=%v", merged, err)
			}
			if len(test.scopes) == 0 {
				return
			}
			cloned.Nodes[0].AccessScopes[0].Identity = "changed"
			if node.AccessScopes[0].Identity != "" || merged.AccessScopes[0].Identity != "" {
				t.Fatal("scope facts alias another snapshot")
			}
			if len(test.scopes[0].Grants) > 0 {
				cloned.Nodes[0].AccessScopes[0].Grants[0].Identity = "changed"
				if node.AccessScopes[0].Grants[0].Identity != "original" || merged.AccessScopes[0].Grants[0].Identity != "original" {
					t.Fatal("scope grants alias another snapshot")
				}
			}
		})
	}
}
