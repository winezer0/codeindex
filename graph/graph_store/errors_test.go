package graph_store

import (
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestValidateNodeIdentity(t *testing.T) {
	canonical := func(scopeID string) string {
		return basetypes.ToNode{
			NodeKind:   basetypes.KindFunction,
			Name:       "Run",
			FilePath:   "main.go",
			StartLine:  1,
			StartCol:   1,
			ScopeID:    scopeID,
			IsResolved: true,
		}.ToNodeID()
	}

	tests := []struct {
		name    string
		node    *basetypes.Node
		wantErr bool
	}{
		{name: "matching scope", node: &basetypes.Node{ID: canonical("scope-a"), ScopeID: "scope-a"}},
		{name: "mismatched scope", node: &basetypes.Node{ID: canonical("scope-a"), ScopeID: "scope-b"}, wantErr: true},
		{name: "opaque legacy ID", node: &basetypes.Node{ID: "main.go::Run", ScopeID: "scope-a"}},
		{name: "unscoped node", node: &basetypes.Node{ID: canonical("scope-a")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateNodeIdentity(test.node)
			if test.wantErr {
				if !errors.Is(err, ErrNodeIdentityScope) {
					t.Fatalf("error = %v, want ErrNodeIdentityScope", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
