package calltarget

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestReceiverInvocationArity shifts only an explicit instance invocation and preserves shared maxima.
func TestReceiverInvocationArity(t *testing.T) {
	for _, test := range []struct {
		name, call, declaration string
		shift                   int
	}{
		{"explicit instance", basetypes.CallReceiverExplicit, basetypes.CallReceiverBound, 1},
		{"bound instance", basetypes.CallReceiverBound, basetypes.CallReceiverBound, 0},
		{"static", basetypes.CallReceiverExplicit, basetypes.CallReceiverNone, 0},
		{"class", basetypes.CallReceiverExplicit, basetypes.CallReceiverClass, 0},
		{"unknown", "", basetypes.CallReceiverBound, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			maximum := 2
			edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCallReceiverMode: test.call}}
			node := &basetypes.Node{Meta: map[string]any{basetypes.MetaReceiverBinding: test.declaration}}
			got := receiverInvocationArity(edge, node, basetypes.ArityRange{Min: 1, Max: &maximum})
			if got.Min != 1+test.shift || *got.Max != 2+test.shift || maximum != 2 {
				t.Fatalf("arity=%+v maximum=%d", got, maximum)
			}
			got = receiverInvocationArity(edge, node, basetypes.ArityRange{Min: 1})
			if got.Min != 1+test.shift || got.Max != nil {
				t.Fatalf("variadic arity=%+v", got)
			}
		})
	}
}
