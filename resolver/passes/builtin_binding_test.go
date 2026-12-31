package passes

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestLanguageBuiltinTargetRespectsCallShape protects the late fallback pass.
func TestLanguageBuiltinTargetRespectsCallShape(t *testing.T) {
	for _, tt := range []struct {
		name   string
		target basetypes.ToNode
		meta   map[string]any
		want   bool
	}{
		{name: "global", target: basetypes.ToNode{Name: "run", NodeKind: basetypes.KindFunction}, want: true},
		{name: "typed member", target: basetypes.ToNode{Method: "run", TypeName: "Alpha", NodeKind: basetypes.KindMethod}},
		{name: "unknown member", target: basetypes.ToNode{Method: "run", TypeName: "*", NodeKind: basetypes.KindMethod}, meta: map[string]any{basetypes.MetaReceiver: "worker"}},
		{name: "import shadow", target: basetypes.ToNode{Name: "run", NodeKind: basetypes.KindFunction}, meta: map[string]any{basetypes.MetaImportShadowed: true}},
		{name: "resolved", target: basetypes.ToNode{Name: "run", NodeKind: basetypes.KindFunction, IsResolved: true}},
		{name: "extension", target: basetypes.ToNode{Method: "let", TypeName: "Alpha", NodeKind: basetypes.KindMethod}, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.target.Language = basetypes.LanguageKotlin
			edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, To: tt.target.InitToNodeID(), Meta: tt.meta}
			target, ok, err := languageBuiltinTarget(t.Context(), nil, edge)
			if err != nil || ok != tt.want {
				t.Fatalf("target=%#v found=%t err=%v, want found=%t", target, ok, err, tt.want)
			}
		})
	}
}
