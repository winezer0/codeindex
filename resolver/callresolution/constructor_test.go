package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestConstructorTarget verifies constructor-call classification.
func TestConstructorTarget(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		req  ConstructorRequest
		want string
	}{
		{name: "type target", req: ConstructorRequest{EdgeKind: basetypes.EdgeCalls, Unresolved: true, Target: basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Client"}}, want: "Client"},
		{name: "constructor marker", req: ConstructorRequest{EdgeKind: basetypes.EdgeCalls, Unresolved: true, Constructor: true, Target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "Client"}}, want: "Client"},
		{name: "resolved"},
		{name: "wrong edge", req: ConstructorRequest{EdgeKind: basetypes.EdgeReads, Unresolved: true, Constructor: true, Target: basetypes.ToNode{Name: "Client"}}},
		{name: "ordinary call", req: ConstructorRequest{EdgeKind: basetypes.EdgeCalls, Unresolved: true, Target: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "run"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ConstructorTarget(test.req); got != test.want {
				t.Fatalf("ConstructorTarget() = %q, want %q", got, test.want)
			}
		})
	}
}
