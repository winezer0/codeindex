package calltarget

import (
	"testing"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveByNameRejectsExplicitUnknownReceiver prevents bare-name member call resolution.
func TestResolveByNameRejectsExplicitUnknownReceiver(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, Name: "upload", TypeName: "UploadController"}
	candidate := &basetypes.Node{ID: "candidate", Kind: basetypes.KindMethod, Name: "upload", TypeName: "UploadController"}
	edge := &basetypes.Edge{
		From: caller.ID, Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaReceiver: "$this->service"},
	}
	ctx := &ResolverContext{
		nodeByID:    map[string]*basetypes.Node{caller.ID: caller, candidate.ID: candidate},
		nodesByName: map[string][]*basetypes.Node{"upload": {candidate}},
	}
	request := resolution.Request{Edge: edge, Caller: caller}
	if (&Resolver{}).resolveByName(ctx, request, "upload") {
		t.Fatal("explicit unknown receiver must not resolve by bare method name")
	}
}
