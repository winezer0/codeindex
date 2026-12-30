package passes

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestKnownStdlibSignaturesRejectEnvelopeGaps checks central imported-call admission and explicit fallback boundaries.
func TestKnownStdlibSignaturesRejectEnvelopeGaps(t *testing.T) {
	for _, tc := range []struct {
		name, pkg, receiver, symbol string
		kind                        basetypes.NodeKind
		arity                       int
		want                        bool
	}{
		{"append scalar", "java.lang", "StringBuilder", "append", basetypes.KindMethod, 1, true},
		{"append slice", "java.lang", "StringBuilder", "append", basetypes.KindMethod, 3, true},
		{"append gap", "java.lang", "StringBuilder", "append", basetypes.KindMethod, 2, false},
		{"exec overflow", "java.lang", "Runtime", "exec", basetypes.KindMethod, 6, false},
		{"method needs receiver", "java.lang", "", "exec", basetypes.KindMethod, 1, false},
		{"unknown method", "java.lang", "Runtime", "unknown", basetypes.KindMethod, 1, false},
		{"empty method", "java.lang", "Runtime", "", basetypes.KindMethod, 1, false},
		{"function valid", "path/filepath", "", "Clean", basetypes.KindFunction, 1, true},
		{"function conflict", "path/filepath", "", "Clean", basetypes.KindFunction, 2, false},
		{"unknown function", "path/filepath", "", "unknown", basetypes.KindFunction, 1, false},
		{"type boundary", "java.lang", "", "StringBuilder", basetypes.KindType, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			language := basetypes.LanguageJava
			if tc.pkg == "path/filepath" {
				language = basetypes.LanguageGo
			}
			target := basetypes.ToNode{NodeKind: tc.kind, PkgName: tc.pkg, TypeName: tc.receiver, Name: tc.symbol}
			edge := &basetypes.Edge{ArgCount: basetypes.ArityPtr(basetypes.ExactArity(tc.arity))}
			require.Equal(t, tc.want, knownStdlibExternalTarget(edge, target, language, false))
		})
	}
}
