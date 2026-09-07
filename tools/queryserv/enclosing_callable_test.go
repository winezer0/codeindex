package queryserv

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestNarrowestContainingCallable(t *testing.T) {
	outer := &basetypes.Node{ID: "outer", Kind: basetypes.KindFunction, StartLine: 10, EndLine: 40}
	inner := &basetypes.Node{ID: "inner", Kind: basetypes.KindClosure, StartLine: 20, EndLine: 25}
	got := narrowestContainingCallable([]*basetypes.Node{outer, inner}, 22, 22)
	if got != inner {
		t.Fatalf("narrowestContainingCallable() = %#v, want inner closure", got)
	}
}
